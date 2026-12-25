import { createLogger } from '../logger';
import { emailService } from '../services/email-service';
import { pushNotificationService } from '../services/push-notification-service';
import { renderPaymentConfirmation, renderPaymentFailure } from '../templates/payment-confirmation';
import { EventConsumer } from './event-consumer';

const logger = createLogger('PaymentConsumer');

/** Message of the payment service, see contracts/payment-event.json. */
export interface PaymentEvent {
  paymentId: string;
  orderId: string;
  userId: string;
  customerName: string;
  customerEmail: string;
  amount: number;
  currency: string;
  status: string;
  failureReason?: string;
  timestamp: string;
}

const PAYMENT_METHOD = 'Card';

export async function handlePaymentSucceeded(event: PaymentEvent): Promise<void> {
  const html = renderPaymentConfirmation({
    ...event,
    paymentMethod: PAYMENT_METHOD,
    transactionDate: event.timestamp,
  });
  await emailService.sendEmail(
    event.customerEmail,
    `Payment Confirmed - Order #${event.orderId}`,
    html
  );
  await pushNotificationService.sendPushNotification(
    event.userId,
    'Payment Successful',
    `Your payment of ${event.currency} $${event.amount.toFixed(2)} for order #${event.orderId} was successful`,
    { paymentId: event.paymentId, orderId: event.orderId, type: 'payment_succeeded' }
  );
  logger.info('Payment confirmation sent', { paymentId: event.paymentId });
}

export async function handlePaymentFailed(event: PaymentEvent): Promise<void> {
  const html = renderPaymentFailure({
    ...event,
    paymentMethod: PAYMENT_METHOD,
    failureReason: event.failureReason || 'Payment could not be processed',
    transactionDate: event.timestamp,
  });
  await emailService.sendEmail(
    event.customerEmail,
    `Payment Failed - Order #${event.orderId}`,
    html
  );
  await pushNotificationService.sendPushNotification(
    event.userId,
    'Payment Failed',
    `Your payment for order #${event.orderId} could not be processed.`,
    { paymentId: event.paymentId, orderId: event.orderId, type: 'payment_failed' }
  );
  logger.info('Payment failure notice sent', { paymentId: event.paymentId });
}

export const paymentConsumer = new EventConsumer<PaymentEvent>('payment_events', {
  'payment.succeeded': handlePaymentSucceeded,
  'payment.failed': handlePaymentFailed,
});
