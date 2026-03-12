export interface PaymentConfirmationData {
    paymentId: string;
    orderId: string;
    customerName: string;
    customerEmail: string;
    amount: number;
    currency: string;
    paymentMethod: string;
    last4?: string;
    transactionDate: string;
}
export declare function renderPaymentConfirmation(data: PaymentConfirmationData): string;
export interface PaymentFailureData {
    paymentId: string;
    orderId: string;
    customerName: string;
    customerEmail: string;
    amount: number;
    currency: string;
    paymentMethod: string;
    last4?: string;
    failureReason: string;
    transactionDate: string;
}
export declare function renderPaymentFailure(data: PaymentFailureData): string;
