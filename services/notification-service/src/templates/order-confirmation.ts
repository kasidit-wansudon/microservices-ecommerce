import { escapeHtml } from './escape';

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

export function renderOrderConfirmation(unsafe: OrderConfirmationData): string {
  const data = escapeHtml(unsafe);
  const itemRows = data.items
    .map(
      (item) => `
      <tr>
        <td style="padding: 12px 16px; border-bottom: 1px solid #e5e7eb; font-size: 14px; color: #374151;">
          ${item.name}
        </td>
        <td style="padding: 12px 16px; border-bottom: 1px solid #e5e7eb; font-size: 14px; color: #374151; text-align: center;">
          ${item.quantity}
        </td>
        <td style="padding: 12px 16px; border-bottom: 1px solid #e5e7eb; font-size: 14px; color: #374151; text-align: right;">
          $${item.price.toFixed(2)}
        </td>
        <td style="padding: 12px 16px; border-bottom: 1px solid #e5e7eb; font-size: 14px; color: #374151; text-align: right;">
          $${(item.quantity * item.price).toFixed(2)}
        </td>
      </tr>`
    )
    .join('');

  const address = data.shippingAddress;

  return `
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Order Confirmation</title>
</head>
<body style="margin: 0; padding: 0; background-color: #f3f4f6; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f3f4f6;">
    <tr>
      <td align="center" style="padding: 40px 20px;">
        <table role="presentation" width="600" cellpadding="0" cellspacing="0" style="background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
          <!-- Header -->
          <tr>
            <td style="background-color: #2563eb; padding: 32px 40px; border-radius: 8px 8px 0 0;">
              <h1 style="margin: 0; color: #ffffff; font-size: 24px; font-weight: 600;">Order Confirmed!</h1>
              <p style="margin: 8px 0 0; color: #bfdbfe; font-size: 14px;">Thank you for your purchase</p>
            </td>
          </tr>

          <!-- Order Info -->
          <tr>
            <td style="padding: 32px 40px 0;">
              <p style="margin: 0; font-size: 16px; color: #374151;">Hi ${data.customerName},</p>
              <p style="margin: 12px 0 0; font-size: 14px; color: #6b7280; line-height: 1.6;">
                We've received your order and it's being processed. Here's a summary of your purchase:
              </p>
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top: 20px; background-color: #f9fafb; border-radius: 6px; padding: 16px;">
                <tr>
                  <td style="padding: 8px 16px;">
                    <span style="font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px;">Order Number</span><br>
                    <span style="font-size: 16px; color: #111827; font-weight: 600;">#${data.orderId}</span>
                  </td>
                  <td style="padding: 8px 16px;" align="right">
                    <span style="font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px;">Order Date</span><br>
                    <span style="font-size: 16px; color: #111827; font-weight: 600;">${data.orderDate}</span>
                  </td>
                </tr>
              </table>
            </td>
          </tr>

          <!-- Items Table -->
          <tr>
            <td style="padding: 24px 40px;">
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="border: 1px solid #e5e7eb; border-radius: 6px; overflow: hidden;">
                <thead>
                  <tr style="background-color: #f9fafb;">
                    <th style="padding: 12px 16px; text-align: left; font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; border-bottom: 1px solid #e5e7eb;">Item</th>
                    <th style="padding: 12px 16px; text-align: center; font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; border-bottom: 1px solid #e5e7eb;">Qty</th>
                    <th style="padding: 12px 16px; text-align: right; font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; border-bottom: 1px solid #e5e7eb;">Price</th>
                    <th style="padding: 12px 16px; text-align: right; font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; border-bottom: 1px solid #e5e7eb;">Total</th>
                  </tr>
                </thead>
                <tbody>
                  ${itemRows}
                </tbody>
              </table>

              <!-- Totals -->
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top: 16px;">
                <tr>
                  <td style="padding: 4px 16px; font-size: 14px; color: #6b7280;">Subtotal</td>
                  <td style="padding: 4px 16px; font-size: 14px; color: #374151; text-align: right;">$${data.subtotal.toFixed(2)}</td>
                </tr>
                <tr>
                  <td style="padding: 4px 16px; font-size: 14px; color: #6b7280;">Tax</td>
                  <td style="padding: 4px 16px; font-size: 14px; color: #374151; text-align: right;">$${data.tax.toFixed(2)}</td>
                </tr>
                <tr>
                  <td style="padding: 4px 16px; font-size: 14px; color: #6b7280;">Shipping</td>
                  <td style="padding: 4px 16px; font-size: 14px; color: #374151; text-align: right;">$${data.shipping.toFixed(2)}</td>
                </tr>
                <tr>
                  <td colspan="2" style="padding: 8px 16px;"><hr style="border: none; border-top: 1px solid #e5e7eb; margin: 0;"></td>
                </tr>
                <tr>
                  <td style="padding: 4px 16px; font-size: 16px; color: #111827; font-weight: 700;">Total</td>
                  <td style="padding: 4px 16px; font-size: 16px; color: #111827; font-weight: 700; text-align: right;">$${data.total.toFixed(2)}</td>
                </tr>
              </table>
            </td>
          </tr>

          <!-- Shipping Address -->
          <tr>
            <td style="padding: 0 40px 32px;">
              <h3 style="margin: 0 0 12px; font-size: 14px; color: #374151; font-weight: 600;">Shipping Address</h3>
              <div style="background-color: #f9fafb; border-radius: 6px; padding: 16px;">
                <p style="margin: 0; font-size: 14px; color: #374151; line-height: 1.6;">
                  ${data.customerName}<br>
                  ${address.street}<br>
                  ${address.city}, ${address.state} ${address.zipCode}<br>
                  ${address.country}
                </p>
              </div>
              ${
                data.estimatedDelivery
                  ? `<p style="margin: 12px 0 0; font-size: 14px; color: #059669; font-weight: 500;">Estimated delivery: ${data.estimatedDelivery}</p>`
                  : ''
              }
            </td>
          </tr>

          <!-- Footer -->
          <tr>
            <td style="background-color: #f9fafb; padding: 24px 40px; border-radius: 0 0 8px 8px; border-top: 1px solid #e5e7eb;">
              <p style="margin: 0; font-size: 12px; color: #9ca3af; text-align: center; line-height: 1.6;">
                If you have any questions about your order, please contact our support team.<br>
                &copy; ${new Date().getFullYear()} E-Commerce Platform. All rights reserved.
              </p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`;
}
