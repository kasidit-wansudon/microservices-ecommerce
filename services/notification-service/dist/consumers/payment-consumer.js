"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.paymentConsumer = exports.PaymentConsumer = void 0;
const amqplib_1 = __importDefault(require("amqplib"));
const config_1 = __importDefault(require("../config"));
const logger_1 = require("../logger");
const email_service_1 = require("../services/email-service");
const push_notification_service_1 = require("../services/push-notification-service");
const payment_confirmation_1 = require("../templates/payment-confirmation");
const logger = (0, logger_1.createLogger)('PaymentConsumer');
const EXCHANGE_NAME = 'payment_events';
const DEAD_LETTER_EXCHANGE = 'payment_events.dlx';
const MAX_RETRIES = 3;
const RETRY_DELAY_MS = 5000;
const RECONNECT_DELAY_MS = 5000;
const MAX_RECONNECT_ATTEMPTS = 10;
class PaymentConsumer {
    constructor() {
        this.connection = null;
        this.channel = null;
        this.reconnectAttempts = 0;
        this.isShuttingDown = false;
    }
    async start() {
        await this.connect();
    }
    async connect() {
        try {
            logger.info(`Connecting to RabbitMQ at ${config_1.default.rabbitmqUrl}`);
            this.connection = await amqplib_1.default.connect(config_1.default.rabbitmqUrl);
            this.reconnectAttempts = 0;
            this.connection.on('error', (err) => {
                logger.error('RabbitMQ connection error', { error: err.message });
            });
            this.connection.on('close', () => {
                if (!this.isShuttingDown) {
                    logger.warn('RabbitMQ connection closed, attempting reconnect...');
                    this.handleReconnect();
                }
            });
            this.channel = await this.connection.createChannel();
            await this.channel.prefetch(10);
            await this.setupExchangesAndQueues();
            await this.startConsuming();
            logger.info('Payment consumer started successfully');
        }
        catch (error) {
            logger.error('Failed to connect to RabbitMQ', {
                error: error instanceof Error ? error.message : String(error),
            });
            await this.handleReconnect();
        }
    }
    async handleReconnect() {
        if (this.isShuttingDown)
            return;
        this.reconnectAttempts++;
        if (this.reconnectAttempts > MAX_RECONNECT_ATTEMPTS) {
            logger.error(`Max reconnection attempts (${MAX_RECONNECT_ATTEMPTS}) reached. Giving up.`);
            return;
        }
        const delay = RECONNECT_DELAY_MS * this.reconnectAttempts;
        logger.info(`Reconnecting in ${delay}ms (attempt ${this.reconnectAttempts}/${MAX_RECONNECT_ATTEMPTS})...`);
        await new Promise((resolve) => setTimeout(resolve, delay));
        await this.connect();
    }
    async setupExchangesAndQueues() {
        if (!this.channel)
            throw new Error('Channel not initialized');
        // Declare dead letter exchange and queues
        await this.channel.assertExchange(DEAD_LETTER_EXCHANGE, 'topic', {
            durable: true,
        });
        await this.channel.assertQueue('payment.succeeded.dlq', {
            durable: true,
        });
        await this.channel.assertQueue('payment.failed.dlq', {
            durable: true,
        });
        await this.channel.bindQueue('payment.succeeded.dlq', DEAD_LETTER_EXCHANGE, 'payment.succeeded');
        await this.channel.bindQueue('payment.failed.dlq', DEAD_LETTER_EXCHANGE, 'payment.failed');
        // Declare main exchange
        await this.channel.assertExchange(EXCHANGE_NAME, 'topic', {
            durable: true,
        });
        // Declare main queues with dead letter routing
        const queueOptions = {
            durable: true,
            arguments: {
                'x-dead-letter-exchange': DEAD_LETTER_EXCHANGE,
            },
        };
        await this.channel.assertQueue('notification.payment.succeeded', queueOptions);
        await this.channel.assertQueue('notification.payment.failed', queueOptions);
        // Bind queues to exchange
        await this.channel.bindQueue('notification.payment.succeeded', EXCHANGE_NAME, 'payment.succeeded');
        await this.channel.bindQueue('notification.payment.failed', EXCHANGE_NAME, 'payment.failed');
        logger.info('Payment exchanges and queues set up successfully');
    }
    async startConsuming() {
        if (!this.channel)
            throw new Error('Channel not initialized');
        await this.channel.consume('notification.payment.succeeded', (msg) => this.handleMessage(msg, this.handlePaymentSucceeded.bind(this)), { noAck: false });
        await this.channel.consume('notification.payment.failed', (msg) => this.handleMessage(msg, this.handlePaymentFailed.bind(this)), { noAck: false });
        logger.info('Consuming from payment event queues');
    }
    async handleMessage(msg, handler) {
        if (!msg || !this.channel)
            return;
        const retryCount = this.getRetryCount(msg);
        try {
            const event = JSON.parse(msg.content.toString());
            logger.info('Received payment event', {
                routingKey: msg.fields.routingKey,
                paymentId: event.paymentId,
                retryCount,
            });
            await handler(event);
            this.channel.ack(msg);
        }
        catch (error) {
            logger.error('Error processing payment event', {
                routingKey: msg.fields.routingKey,
                retryCount,
                error: error instanceof Error ? error.message : String(error),
            });
            if (retryCount < MAX_RETRIES) {
                logger.info(`Retrying message (attempt ${retryCount + 1}/${MAX_RETRIES})`);
                this.channel.nack(msg, false, false);
                await this.retryMessage(msg, retryCount + 1);
            }
            else {
                logger.error('Max retries exceeded, sending to DLQ', {
                    routingKey: msg.fields.routingKey,
                    retryCount,
                });
                this.channel.nack(msg, false, false);
            }
        }
    }
    getRetryCount(msg) {
        const headers = msg.properties.headers;
        if (headers && typeof headers['x-retry-count'] === 'number') {
            return headers['x-retry-count'];
        }
        if (headers && Array.isArray(headers['x-death'])) {
            const deaths = headers['x-death'];
            return deaths.reduce((sum, d) => sum + (d.count || 0), 0);
        }
        return 0;
    }
    async retryMessage(originalMsg, retryCount) {
        if (!this.channel)
            return;
        await new Promise((resolve) => setTimeout(resolve, RETRY_DELAY_MS));
        this.channel.publish(EXCHANGE_NAME, originalMsg.fields.routingKey, originalMsg.content, {
            persistent: true,
            headers: {
                ...originalMsg.properties.headers,
                'x-retry-count': retryCount,
            },
        });
    }
    async handlePaymentSucceeded(event) {
        logger.info('Processing payment.succeeded event', {
            paymentId: event.paymentId,
            orderId: event.orderId,
        });
        const templateData = {
            paymentId: event.paymentId,
            orderId: event.orderId,
            customerName: event.customerName,
            customerEmail: event.customerEmail,
            amount: event.amount,
            currency: event.currency,
            paymentMethod: event.paymentMethod,
            last4: event.last4,
            transactionDate: event.timestamp,
        };
        const html = (0, payment_confirmation_1.renderPaymentConfirmation)(templateData);
        await email_service_1.emailService.sendEmail(event.customerEmail, `Payment Confirmed - Order #${event.orderId}`, html);
        await push_notification_service_1.pushNotificationService.sendPushNotification(event.userId, 'Payment Successful', `Your payment of ${event.currency} $${event.amount.toFixed(2)} for order #${event.orderId} was successful`, {
            paymentId: event.paymentId,
            orderId: event.orderId,
            type: 'payment_succeeded',
        });
        logger.info('Payment confirmation notifications sent', {
            paymentId: event.paymentId,
            orderId: event.orderId,
        });
    }
    async handlePaymentFailed(event) {
        logger.info('Processing payment.failed event', {
            paymentId: event.paymentId,
            orderId: event.orderId,
        });
        const templateData = {
            paymentId: event.paymentId,
            orderId: event.orderId,
            customerName: event.customerName,
            customerEmail: event.customerEmail,
            amount: event.amount,
            currency: event.currency,
            paymentMethod: event.paymentMethod,
            last4: event.last4,
            failureReason: event.failureReason || 'Payment could not be processed',
            transactionDate: event.timestamp,
        };
        const html = (0, payment_confirmation_1.renderPaymentFailure)(templateData);
        await email_service_1.emailService.sendEmail(event.customerEmail, `Payment Failed - Order #${event.orderId}`, html);
        await push_notification_service_1.pushNotificationService.sendPushNotification(event.userId, 'Payment Failed', `Your payment for order #${event.orderId} could not be processed. Please try again.`, {
            paymentId: event.paymentId,
            orderId: event.orderId,
            type: 'payment_failed',
        });
        logger.info('Payment failure notifications sent', {
            paymentId: event.paymentId,
            orderId: event.orderId,
        });
    }
    async shutdown() {
        this.isShuttingDown = true;
        logger.info('Shutting down payment consumer...');
        try {
            if (this.channel) {
                await this.channel.close();
                this.channel = null;
            }
            if (this.connection) {
                await this.connection.close();
                this.connection = null;
            }
            logger.info('Payment consumer shut down successfully');
        }
        catch (error) {
            logger.error('Error during payment consumer shutdown', {
                error: error instanceof Error ? error.message : String(error),
            });
        }
    }
}
exports.PaymentConsumer = PaymentConsumer;
exports.paymentConsumer = new PaymentConsumer();
//# sourceMappingURL=payment-consumer.js.map