import { Logger } from 'winston';
import { createLogger } from '../logger';

const logger: Logger = createLogger('PushNotificationService');

/**
 * Stands in for a push provider (FCM, APNs, ...). None is connected: this only
 * writes to the log what would have been sent.
 */
export class PushNotificationService {
  async sendPushNotification(
    userId: string,
    title: string,
    body: string,
    data?: Record<string, string>
  ): Promise<void> {
    logger.info('Push notification (not sent, no provider connected)', {
      userId,
      title,
      body,
      data,
    });
  }
}

export const pushNotificationService = new PushNotificationService();
