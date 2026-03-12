export interface OrderStatusUpdateData {
    orderId: string;
    customerName: string;
    customerEmail: string;
    previousStatus: string;
    newStatus: string;
    statusMessage: string;
    trackingNumber?: string;
    trackingUrl?: string;
    updatedAt: string;
}
export declare function renderOrderStatusUpdate(data: OrderStatusUpdateData): string;
export declare function renderOrderCancellation(data: OrderStatusUpdateData): string;
