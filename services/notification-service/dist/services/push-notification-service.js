"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.pushNotificationService = exports.PushNotificationService = void 0;
const config_1 = __importDefault(require("../config"));
const logger_1 = require("../logger");
const logger = (0, logger_1.createLogger)('PushNotificationService');
class PushNotificationService {
    constructor() {
        this.apiKey = config_1.default.pushNotificationKey;
        this.isConfigured = !!this.apiKey;
        if (!this.isConfigured) {
            logger.warn('Push notification key not configured. Notifications will be logged only.');
        }
        else {
            logger.info('Push notification service initialized');
        }
    }
    async sendPushNotification(userId, title, body, data) {
        const payload = { userId, title, body, data };
        if (!this.isConfigured) {
            logger.info('Push notification (not sent - not configured):', payload);
            return;
        }
        try {
            // Placeholder: In production, this would integrate with FCM, APNs, or a
            // push notification provider using this.apiKey for authentication.
            logger.info('Push notification dispatched', {
                userId,
                title,
                body,
                dataKeys: data ? Object.keys(data) : [],
            });
        }
        catch (error) {
            logger.error('Failed to send push notification', {
                userId,
                title,
                error: error instanceof Error ? error.message : String(error),
            });
            throw error;
        }
    }
    async sendBulkPushNotifications(notifications) {
        logger.info(`Sending ${notifications.length} bulk push notifications`);
        const results = await Promise.allSettled(notifications.map((n) => this.sendPushNotification(n.userId, n.title, n.body, n.data)));
        const failed = results.filter((r) => r.status === 'rejected').length;
        if (failed > 0) {
            logger.warn(`${failed}/${notifications.length} push notifications failed`);
        }
    }
}
exports.PushNotificationService = PushNotificationService;
exports.pushNotificationService = new PushNotificationService();
//# sourceMappingURL=push-notification-service.js.map