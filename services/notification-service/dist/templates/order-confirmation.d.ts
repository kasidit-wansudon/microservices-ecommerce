export interface OrderConfirmationData {
    orderId: string;
    customerName: string;
    customerEmail: string;
    items: Array<{
        name: string;
        quantity: number;
        price: number;
    }>;
    subtotal: number;
    tax: number;
    shipping: number;
    total: number;
    shippingAddress: {
        street: string;
        city: string;
        state: string;
        zipCode: string;
        country: string;
    };
    estimatedDelivery?: string;
    orderDate: string;
}
export declare function renderOrderConfirmation(data: OrderConfirmationData): string;
