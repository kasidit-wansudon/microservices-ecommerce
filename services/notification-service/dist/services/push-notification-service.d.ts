export interface PushNotificationPayload {
    userId: string;
    title: string;
    body: string;
    data?: Record<string, string>;
}
export declare class PushNotificationService {
    private apiKey;
    private isConfigured;
    constructor();
    sendPushNotification(userId: string, title: string, body: string, data?: Record<string, string>): Promise<void>;
    sendBulkPushNotifications(notifications: PushNotificationPayload[]): Promise<void>;
}
export declare const pushNotificationService: PushNotificationService;
