import { Logger } from 'winston';
import config from '../config';
import { createLogger } from '../logger';

const logger: Logger = createLogger('PushNotificationService');

export interface PushNotificationPayload {
  userId: string;
  title: string;
  body: string;
  data?: Record<string, string>;
}

export class PushNotificationService {
  private apiKey: string;
  private isConfigured: boolean;

  constructor() {
    this.apiKey = config.pushNotificationKey;
    this.isConfigured = !!this.apiKey;

    if (!this.isConfigured) {
      logger.warn(
        'Push notification key not configured. Notifications will be logged only.'
      );
    } else {
      logger.info('Push notification service initialized');
    }
  }

  async sendPushNotification(
    userId: string,
    title: string,
    body: string,
    data?: Record<string, string>
  ): Promise<void> {
    const payload: PushNotificationPayload = { userId, title, body, data };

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
    } catch (error) {
      logger.error('Failed to send push notification', {
        userId,
        title,
        error: error instanceof Error ? error.message : String(error),
      });
      throw error;
    }
  }

  async sendBulkPushNotifications(
    notifications: PushNotificationPayload[]
  ): Promise<void> {
    logger.info(`Sending ${notifications.length} bulk push notifications`);

    const results = await Promise.allSettled(
      notifications.map((n) =>
        this.sendPushNotification(n.userId, n.title, n.body, n.data)
      )
    );

    const failed = results.filter((r) => r.status === 'rejected').length;
    if (failed > 0) {
      logger.warn(`${failed}/${notifications.length} push notifications failed`);
    }
  }
}

export const pushNotificationService = new PushNotificationService();
