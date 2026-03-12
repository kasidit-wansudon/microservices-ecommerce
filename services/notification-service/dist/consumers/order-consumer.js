"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.orderConsumer = exports.OrderConsumer = void 0;
const amqplib_1 = __importDefault(require("amqplib"));
const config_1 = __importDefault(require("../config"));
const logger_1 = require("../logger");
const email_service_1 = require("../services/email-service");
const push_notification_service_1 = require("../services/push-notification-service");
const order_confirmation_1 = require("../templates/order-confirmation");
const order_status_update_1 = require("../templates/order-status-update");
const logger = (0, logger_1.createLogger)('OrderConsumer');
const EXCHANGE_NAME = 'order_events';
const DEAD_LETTER_EXCHANGE = 'order_events.dlx';
const MAX_RETRIES = 3;
const RETRY_DELAY_MS = 5000;
const RECONNECT_DELAY_MS = 5000;
const MAX_RECONNECT_ATTEMPTS = 10;
class OrderConsumer {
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
            logger.info('Order consumer started successfully');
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
        await this.channel.assertQueue('order.created.dlq', {
            durable: true,
        });
        await this.channel.assertQueue('order.updated.dlq', {
            durable: true,
        });
        await this.channel.assertQueue('order.cancelled.dlq', {
            durable: true,
        });
        await this.channel.bindQueue('order.created.dlq', DEAD_LETTER_EXCHANGE, 'order.created');
        await this.channel.bindQueue('order.updated.dlq', DEAD_LETTER_EXCHANGE, 'order.updated');
        await this.channel.bindQueue('order.cancelled.dlq', DEAD_LETTER_EXCHANGE, 'order.cancelled');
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
        await this.channel.assertQueue('notification.order.created', queueOptions);
        await this.channel.assertQueue('notification.order.updated', queueOptions);
        await this.channel.assertQueue('notification.order.cancelled', queueOptions);
        // Bind queues to exchange
        await this.channel.bindQueue('notification.order.created', EXCHANGE_NAME, 'order.created');
        await this.channel.bindQueue('notification.order.updated', EXCHANGE_NAME, 'order.updated');
        await this.channel.bindQueue('notification.order.cancelled', EXCHANGE_NAME, 'order.cancelled');
        logger.info('Exchanges and queues set up successfully');
    }
    async startConsuming() {
        if (!this.channel)
            throw new Error('Channel not initialized');
        await this.channel.consume('notification.order.created', (msg) => this.handleMessage(msg, this.handleOrderCreated.bind(this)), { noAck: false });
        await this.channel.consume('notification.order.updated', (msg) => this.handleMessage(msg, this.handleOrderUpdated.bind(this)), { noAck: false });
        await this.channel.consume('notification.order.cancelled', (msg) => this.handleMessage(msg, this.handleOrderCancelled.bind(this)), { noAck: false });
        logger.info('Consuming from order event queues');
    }
    async handleMessage(msg, handler) {
        if (!msg || !this.channel)
            return;
        const retryCount = this.getRetryCount(msg);
        try {
            const event = JSON.parse(msg.content.toString());
            logger.info('Received order event', {
                routingKey: msg.fields.routingKey,
                orderId: event.orderId,
                retryCount,
            });
            await handler(event);
            this.channel.ack(msg);
        }
        catch (error) {
            logger.error('Error processing order event', {
                routingKey: msg.fields.routingKey,
                retryCount,
                error: error instanceof Error ? error.message : String(error),
            });
            if (retryCount < MAX_RETRIES) {
                // Requeue with incremented retry count
                logger.info(`Retrying message (attempt ${retryCount + 1}/${MAX_RETRIES})`);
                this.channel.nack(msg, false, false);
                // Publish back to the queue with retry header after a delay
                await this.retryMessage(msg, retryCount + 1);
            }
            else {
                // Max retries exceeded, send to dead letter queue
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
        // Check x-death header for DLQ retry count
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
    async handleOrderCreated(event) {
        logger.info('Processing order.created event', { orderId: event.orderId });
        const templateData = {
            orderId: event.orderId,
            customerName: event.customerName,
            customerEmail: event.customerEmail,
            items: event.items,
            subtotal: event.subtotal,
            tax: event.tax,
            shipping: event.shipping,
            total: event.total,
            shippingAddress: event.shippingAddress,
            estimatedDelivery: event.estimatedDelivery,
            orderDate: event.timestamp,
        };
        const html = (0, order_confirmation_1.renderOrderConfirmation)(templateData);
        await email_service_1.emailService.sendEmail(event.customerEmail, `Order Confirmation - #${event.orderId}`, html);
        await push_notification_service_1.pushNotificationService.sendPushNotification(event.userId, 'Order Confirmed', `Your order #${event.orderId} has been placed successfully!`, { orderId: event.orderId, type: 'order_created' });
        logger.info('Order confirmation notifications sent', {
            orderId: event.orderId,
        });
    }
    async handleOrderUpdated(event) {
        logger.info('Processing order.updated event', {
            orderId: event.orderId,
            newStatus: event.status,
        });
        const templateData = {
            orderId: event.orderId,
            customerName: event.customerName,
            customerEmail: event.customerEmail,
            previousStatus: event.previousStatus || 'unknown',
            newStatus: event.status,
            statusMessage: `Your order #${event.orderId} status has been updated to "${event.status}".`,
            trackingNumber: event.trackingNumber,
            trackingUrl: event.trackingUrl,
            updatedAt: event.timestamp,
        };
        const html = (0, order_status_update_1.renderOrderStatusUpdate)(templateData);
        await email_service_1.emailService.sendEmail(event.customerEmail, `Order Update - #${event.orderId} is now ${event.status}`, html);
        await push_notification_service_1.pushNotificationService.sendPushNotification(event.userId, 'Order Updated', `Your order #${event.orderId} is now ${event.status}`, { orderId: event.orderId, type: 'order_updated', status: event.status });
        logger.info('Order status update notifications sent', {
            orderId: event.orderId,
            status: event.status,
        });
    }
    async handleOrderCancelled(event) {
        logger.info('Processing order.cancelled event', {
            orderId: event.orderId,
        });
        const templateData = {
            orderId: event.orderId,
            customerName: event.customerName,
            customerEmail: event.customerEmail,
            previousStatus: event.previousStatus || event.status,
            newStatus: 'cancelled',
            statusMessage: event.cancellationReason
                ? `Your order #${event.orderId} has been cancelled. Reason: ${event.cancellationReason}`
                : `Your order #${event.orderId} has been cancelled. If you did not request this cancellation, please contact our support team.`,
            updatedAt: event.timestamp,
        };
        const html = (0, order_status_update_1.renderOrderCancellation)(templateData);
        await email_service_1.emailService.sendEmail(event.customerEmail, `Order Cancelled - #${event.orderId}`, html);
        await push_notification_service_1.pushNotificationService.sendPushNotification(event.userId, 'Order Cancelled', `Your order #${event.orderId} has been cancelled`, { orderId: event.orderId, type: 'order_cancelled' });
        logger.info('Order cancellation notifications sent', {
            orderId: event.orderId,
        });
    }
    async shutdown() {
        this.isShuttingDown = true;
        logger.info('Shutting down order consumer...');
        try {
            if (this.channel) {
                await this.channel.close();
                this.channel = null;
            }
            if (this.connection) {
                await this.connection.close();
                this.connection = null;
            }
            logger.info('Order consumer shut down successfully');
        }
        catch (error) {
            logger.error('Error during order consumer shutdown', {
                error: error instanceof Error ? error.message : String(error),
            });
        }
    }
}
exports.OrderConsumer = OrderConsumer;
exports.orderConsumer = new OrderConsumer();
//# sourceMappingURL=order-consumer.js.map