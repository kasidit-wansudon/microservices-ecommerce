import express, { Request, Response } from 'express';
import config from './config';
import { createLogger } from './logger';
import { orderConsumer } from './consumers/order-consumer';
import { paymentConsumer } from './consumers/payment-consumer';
import { emailService } from './services/email-service';

const logger = createLogger('Main');

const app = express();
app.use(express.json());

// Health check endpoint
app.get('/health', (_req: Request, res: Response) => {
  res.status(200).json({
    status: 'healthy',
    service: 'notification-service',
    timestamp: new Date().toISOString(),
    uptime: process.uptime(),
  });
});

// Readiness check endpoint
app.get('/ready', (_req: Request, res: Response) => {
  const ready = orderConsumer.isReady && paymentConsumer.isReady;
  res.status(ready ? 200 : 503).json({
    status: ready ? 'ready' : 'waiting for RabbitMQ',
    service: 'notification-service',
    timestamp: new Date().toISOString(),
  });
});

async function startServer(): Promise<void> {
  return new Promise((resolve) => {
    app.listen(config.port, () => {
      logger.info(`Notification service listening on port ${config.port}`);
      resolve();
    });
  });
}

async function shutdown(signal: string): Promise<void> {
  logger.info(`Received ${signal}. Starting graceful shutdown...`);

  try {
    await Promise.allSettled([
      orderConsumer.shutdown(),
      paymentConsumer.shutdown(),
    ]);
    logger.info('Graceful shutdown completed');
    process.exit(0);
  } catch (error) {
    logger.error('Error during graceful shutdown', {
      error: error instanceof Error ? error.message : String(error),
    });
    process.exit(1);
  }
}

// Register shutdown handlers
process.on('SIGTERM', () => shutdown('SIGTERM'));
process.on('SIGINT', () => shutdown('SIGINT'));

// Handle uncaught errors
process.on('uncaughtException', (error: Error) => {
  logger.error('Uncaught exception', { error: error.message, stack: error.stack });
  process.exit(1);
});

process.on('unhandledRejection', (reason: unknown) => {
  logger.error('Unhandled rejection', {
    reason: reason instanceof Error ? reason.message : String(reason),
  });
});

// Main entry point
async function main(): Promise<void> {
  logger.info('Starting notification service...');

  // Verify SMTP connection (non-blocking)
  emailService.verifyConnection().catch(() => {
    logger.warn('SMTP verification failed - emails will be logged');
  });

  await startServer();
  // Returns only once RabbitMQ is there; until then /ready answers 503.
  await Promise.all([orderConsumer.start(), paymentConsumer.start()]);

  logger.info('Notification service is fully operational');
}

main().catch((error) => {
  logger.error('Fatal error starting notification service', {
    error: error instanceof Error ? error.message : String(error),
  });
  process.exit(1);
});
