import amqplib, { Channel, ChannelModel, ConsumeMessage } from 'amqplib';
import { Logger } from 'winston';
import config from '../config';
import { createLogger } from '../logger';

const MAX_RETRIES = 3;
const RETRY_DELAY_MS = 5000;
const MAX_RECONNECT_DELAY_MS = 30000;

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Reads events of one topic exchange. Every routing key has its own queue and
 * its own dead letter queue. A handler that fails is tried again up to
 * MAX_RETRIES times, after that the message goes to the dead letter queue.
 */
export class EventConsumer<E> {
  private connection: ChannelModel | null = null;
  private channel: Channel | null = null;
  private isShuttingDown = false;
  private readonly logger: Logger;

  constructor(
    private readonly exchange: string,
    private readonly handlers: Record<string, (event: E) => Promise<void>>,
    private readonly retryDelayMs = RETRY_DELAY_MS
  ) {
    this.logger = createLogger(`Consumer:${exchange}`);
  }

  get isReady(): boolean {
    return this.channel !== null;
  }

  /** Connects, and keeps trying until the broker is there. */
  async start(): Promise<void> {
    for (let attempt = 1; !this.isShuttingDown; attempt++) {
      try {
        await this.connect();
        this.logger.info('Consumer started');
        return;
      } catch (error) {
        const delay = Math.min(attempt * 1000, MAX_RECONNECT_DELAY_MS);
        this.logger.error(`Cannot reach RabbitMQ, next attempt in ${delay}ms`, {
          error: error instanceof Error ? error.message : String(error),
        });
        await this.disconnect();
        await sleep(delay);
      }
    }
  }

  private async connect(): Promise<void> {
    const connection = await amqplib.connect(config.rabbitmqUrl);
    this.connection = connection;
    connection.on('error', (err: Error) => {
      this.logger.error('RabbitMQ connection error', { error: err.message });
    });

    const channel = await connection.createChannel();
    channel.on('error', (err: Error) => {
      this.logger.error('RabbitMQ channel error', { error: err.message });
      connection.close().catch(() => undefined);
    });
    await channel.prefetch(10);

    const deadLetterExchange = `${this.exchange}.dlx`;
    await channel.assertExchange(this.exchange, 'topic', { durable: true });
    await channel.assertExchange(deadLetterExchange, 'topic', { durable: true });

    for (const [routingKey, handler] of Object.entries(this.handlers)) {
      const queue = `notification.${routingKey}`;
      await channel.assertQueue(`${queue}.dlq`, { durable: true });
      await channel.bindQueue(`${queue}.dlq`, deadLetterExchange, routingKey);
      await channel.assertQueue(queue, {
        durable: true,
        // A retried message arrives through the queue's name, so the key for the
        // dead letter exchange has to be fixed here.
        deadLetterExchange,
        deadLetterRoutingKey: routingKey,
      });
      await channel.bindQueue(queue, this.exchange, routingKey);
      await channel.consume(queue, (msg) => this.handleMessage(channel, queue, msg, handler), {
        noAck: false,
      });
    }

    // Only now: a connection that breaks earlier is start()'s business.
    connection.on('close', () => {
      this.channel = null;
      this.connection = null;
      if (!this.isShuttingDown) {
        this.logger.warn('RabbitMQ connection lost, connecting again');
        void this.start();
      }
    });
    this.channel = channel;
  }

  async handleMessage(
    channel: Pick<Channel, 'ack' | 'nack' | 'sendToQueue'>,
    queue: string,
    msg: ConsumeMessage | null,
    handler: (event: E) => Promise<void>
  ): Promise<void> {
    if (!msg) return;

    const retryCount = Number(msg.properties.headers?.['x-retry-count'] ?? 0);
    try {
      await handler(JSON.parse(msg.content.toString()) as E);
      channel.ack(msg);
      return;
    } catch (error) {
      this.logger.error('Error processing event', {
        queue,
        retryCount,
        error: error instanceof Error ? error.message : String(error),
      });
    }

    try {
      if (retryCount >= MAX_RETRIES) {
        channel.nack(msg, false, false); // to the dead letter queue
        return;
      }
      await sleep(this.retryDelayMs);
      // Straight to this queue. Publishing to the exchange would deliver the
      // event a second time to every other service that listens to it.
      channel.sendToQueue(queue, msg.content, {
        persistent: true,
        contentType: msg.properties.contentType,
        headers: { ...msg.properties.headers, 'x-retry-count': retryCount + 1 },
      });
      channel.ack(msg);
    } catch (error) {
      // The channel was closed in the meantime; the broker delivers it again.
      this.logger.warn('Could not settle message', {
        queue,
        error: error instanceof Error ? error.message : String(error),
      });
    }
  }

  private async disconnect(): Promise<void> {
    const { connection } = this;
    this.channel = null;
    this.connection = null;
    await connection?.close().catch(() => undefined);
  }

  async shutdown(): Promise<void> {
    this.isShuttingDown = true;
    await this.disconnect();
    this.logger.info('Consumer shut down');
  }
}
