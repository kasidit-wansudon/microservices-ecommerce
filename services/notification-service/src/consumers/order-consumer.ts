import { createLogger } from '../logger';
import { emailService } from '../services/email-service';
import { pushNotificationService } from '../services/push-notification-service';
import { renderOrderConfirmation } from '../templates/order-confirmation';
import { renderOrderStatusUpdate, renderOrderCancellation } from '../templates/order-status-update';
import { EventConsumer } from './event-consumer';

const logger = createLogger('OrderConsumer');

/** Message of the order service, see contracts/order-event.json. */
export interface OrderEvent {
  orderId: string;
  userId: string;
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
  status: string;
  previousStatus?: string;
  cancellationReason?: string;
  timestamp: string;
}

export async function handleOrderConfirmed(event: OrderEvent): Promise<void> {
  const html = renderOrderConfirmation({ ...event, orderDate: event.timestamp });
  await emailService.sendEmail(
    event.customerEmail,
    `Order Confirmation - #${event.orderId}`,
    html
  );
  await pushNotificationService.sendPushNotification(
    event.userId,
    'Order Confirmed',
    `Your order #${event.orderId} has been placed successfully!`,
    { orderId: event.orderId, type: 'order_confirmed' }
  );
  logger.info('Order confirmation sent', { orderId: event.orderId });
}

export async function handleOrderUpdated(event: OrderEvent): Promise<void> {
  const html = renderOrderStatusUpdate({
    orderId: event.orderId,
    customerName: event.customerName,
    customerEmail: event.customerEmail,
    previousStatus: event.previousStatus || 'unknown',
    newStatus: event.status,
    statusMessage: `Your order #${event.orderId} status has been updated to "${event.status}".`,
    updatedAt: event.timestamp,
  });
  await emailService.sendEmail(
    event.customerEmail,
    `Order Update - #${event.orderId} is now ${event.status}`,
    html
  );
  await pushNotificationService.sendPushNotification(
    event.userId,
    'Order Updated',
    `Your order #${event.orderId} is now ${event.status}`,
    { orderId: event.orderId, type: 'order_updated', status: event.status }
  );
  logger.info('Order status update sent', { orderId: event.orderId, status: event.status });
}

export async function handleOrderCancelled(event: OrderEvent): Promise<void> {
  const html = renderOrderCancellation({
    orderId: event.orderId,
    customerName: event.customerName,
    customerEmail: event.customerEmail,
    previousStatus: event.previousStatus || event.status,
    newStatus: 'cancelled',
    statusMessage: event.cancellationReason
      ? `Your order #${event.orderId} has been cancelled. Reason: ${event.cancellationReason}`
      : `Your order #${event.orderId} has been cancelled. If you did not request this cancellation, please contact our support team.`,
    updatedAt: event.timestamp,
  });
  await emailService.sendEmail(event.customerEmail, `Order Cancelled - #${event.orderId}`, html);
  await pushNotificationService.sendPushNotification(
    event.userId,
    'Order Cancelled',
    `Your order #${event.orderId} has been cancelled`,
    { orderId: event.orderId, type: 'order_cancelled' }
  );
  logger.info('Order cancellation sent', { orderId: event.orderId });
}

export const orderConsumer = new EventConsumer<OrderEvent>('order_events', {
  'order.confirmed': handleOrderConfirmed,
  'order.updated': handleOrderUpdated,
  'order.cancelled': handleOrderCancelled,
});
