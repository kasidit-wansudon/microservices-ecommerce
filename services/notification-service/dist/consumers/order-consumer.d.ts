export declare class OrderConsumer {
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
    private handleOrderCreated;
    private handleOrderUpdated;
    private handleOrderCancelled;
    shutdown(): Promise<void>;
}
export declare const orderConsumer: OrderConsumer;
