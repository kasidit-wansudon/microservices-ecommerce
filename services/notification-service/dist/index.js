"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const express_1 = __importDefault(require("express"));
const config_1 = __importDefault(require("./config"));
const logger_1 = require("./logger");
const order_consumer_1 = require("./consumers/order-consumer");
const payment_consumer_1 = require("./consumers/payment-consumer");
const email_service_1 = require("./services/email-service");
const logger = (0, logger_1.createLogger)('Main');
const app = (0, express_1.default)();
app.use(express_1.default.json());
// Health check endpoint
app.get('/health', (_req, res) => {
    res.status(200).json({
        status: 'healthy',
        service: 'notification-service',
        timestamp: new Date().toISOString(),
        uptime: process.uptime(),
    });
});
// Readiness check endpoint
app.get('/ready', (_req, res) => {
    res.status(200).json({
        status: 'ready',
        service: 'notification-service',
        timestamp: new Date().toISOString(),
    });
});
async function startConsumers() {
    logger.info('Starting RabbitMQ consumers...');
    try {
        await Promise.all([order_consumer_1.orderConsumer.start(), payment_consumer_1.paymentConsumer.start()]);
        logger.info('All consumers started successfully');
    }
    catch (error) {
        logger.error('Failed to start consumers', {
            error: error instanceof Error ? error.message : String(error),
        });
        // Consumers have internal reconnection logic, so we log but do not exit
    }
}
async function startServer() {
    return new Promise((resolve) => {
        app.listen(config_1.default.port, () => {
            logger.info(`Notification service listening on port ${config_1.default.port}`);
            resolve();
        });
    });
}
async function shutdown(signal) {
    logger.info(`Received ${signal}. Starting graceful shutdown...`);
    try {
        await Promise.allSettled([
            order_consumer_1.orderConsumer.shutdown(),
            payment_consumer_1.paymentConsumer.shutdown(),
        ]);
        logger.info('Graceful shutdown completed');
        process.exit(0);
    }
    catch (error) {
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
process.on('uncaughtException', (error) => {
    logger.error('Uncaught exception', { error: error.message, stack: error.stack });
    process.exit(1);
});
process.on('unhandledRejection', (reason) => {
    logger.error('Unhandled rejection', {
        reason: reason instanceof Error ? reason.message : String(reason),
    });
});
// Main entry point
async function main() {
    logger.info('Starting notification service...');
    // Verify SMTP connection (non-blocking)
    email_service_1.emailService.verifyConnection().catch(() => {
        logger.warn('SMTP verification failed - emails will be logged');
    });
    await startServer();
    await startConsumers();
    logger.info('Notification service is fully operational');
}
main().catch((error) => {
    logger.error('Fatal error starting notification service', {
        error: error instanceof Error ? error.message : String(error),
    });
    process.exit(1);
});
//# sourceMappingURL=index.js.map