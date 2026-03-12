export declare class PaymentConsumer {
    private connection;
    private channel;
    private reconnectAttempts;
    private isShuttingDown;
    start(): Promise<void>;
    private connect;
    private handleReconnect;
    private setupExchangesAndQueues;
    private startConsuming;
    private handleMessage;
    private getRetryCount;
    private retryMessage;
    private handlePaymentSucceeded;
    private handlePaymentFailed;
    shutdown(): Promise<void>;
}
export declare const paymentConsumer: PaymentConsumer;
