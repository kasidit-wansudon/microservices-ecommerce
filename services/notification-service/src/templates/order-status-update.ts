import { escapeHtml } from './escape';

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

const STATUS_COLORS: Record<string, { bg: string; text: string; accent: string }> = {
  processing: { bg: '#eff6ff', text: '#1e40af', accent: '#2563eb' },
  shipped: { bg: '#f0fdf4', text: '#166534', accent: '#16a34a' },
  delivered: { bg: '#f0fdf4', text: '#166534', accent: '#059669' },
  cancelled: { bg: '#fef2f2', text: '#991b1b', accent: '#dc2626' },
  refunded: { bg: '#fefce8', text: '#854d0e', accent: '#ca8a04' },
  default: { bg: '#f3f4f6', text: '#374151', accent: '#6b7280' },
};

function getStatusColor(status: string): { bg: string; text: string; accent: string } {
  return STATUS_COLORS[status.toLowerCase()] || STATUS_COLORS['default'];
}

function getStatusIcon(status: string): string {
  const icons: Record<string, string> = {
    processing: '&#9881;',    // gear
    shipped: '&#128666;',     // truck
    delivered: '&#9989;',     // checkmark
    cancelled: '&#10060;',    // cross
    refunded: '&#128176;',    // money
  };
  return icons[status.toLowerCase()] || '&#128276;'; // bell default
}

export function renderOrderStatusUpdate(unsafe: OrderStatusUpdateData): string {
  const data = escapeHtml(unsafe);
  const colors = getStatusColor(data.newStatus);
  const icon = getStatusIcon(data.newStatus);

  const trackingSection = data.trackingNumber
    ? `
      <tr>
        <td style="padding: 0 40px 24px;">
          <div style="background-color: #eff6ff; border: 1px solid #bfdbfe; border-radius: 6px; padding: 16px;">
            <p style="margin: 0 0 4px; font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px;">Tracking Number</p>
            <p style="margin: 0; font-size: 16px; color: #1e40af; font-weight: 600; font-family: monospace;">
              ${
                data.trackingUrl
                  ? `<a href="${data.trackingUrl}" style="color: #1e40af; text-decoration: underline;">${data.trackingNumber}</a>`
                  : data.trackingNumber
              }
            </p>
          </div>
        </td>
      </tr>`
    : '';

  return `
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Order Status Update</title>
</head>
<body style="margin: 0; padding: 0; background-color: #f3f4f6; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f3f4f6;">
    <tr>
      <td align="center" style="padding: 40px 20px;">
        <table role="presentation" width="600" cellpadding="0" cellspacing="0" style="background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
          <!-- Header -->
          <tr>
            <td style="background-color: ${colors.accent}; padding: 32px 40px; border-radius: 8px 8px 0 0; text-align: center;">
              <div style="font-size: 36px; margin-bottom: 12px;">${icon}</div>
              <h1 style="margin: 0; color: #ffffff; font-size: 24px; font-weight: 600;">Order Status Update</h1>
              <p style="margin: 8px 0 0; color: rgba(255,255,255,0.8); font-size: 14px;">Order #${data.orderId}</p>
            </td>
          </tr>

          <!-- Body -->
          <tr>
            <td style="padding: 32px 40px;">
              <p style="margin: 0 0 20px; font-size: 16px; color: #374151;">Hi ${data.customerName},</p>
              <p style="margin: 0 0 24px; font-size: 14px; color: #6b7280; line-height: 1.6;">
                ${data.statusMessage}
              </p>

              <!-- Status Badge -->
              <div style="text-align: center; margin-bottom: 24px;">
                <table role="presentation" cellpadding="0" cellspacing="0" style="margin: 0 auto;">
                  <tr>
                    <td style="background-color: #f3f4f6; border-radius: 20px; padding: 8px 20px; font-size: 13px; color: #6b7280; text-decoration: line-through;">
                      ${data.previousStatus.toUpperCase()}
                    </td>
                    <td style="padding: 0 12px; font-size: 18px; color: #9ca3af;">&#8594;</td>
                    <td style="background-color: ${colors.bg}; border-radius: 20px; padding: 8px 20px; font-size: 13px; color: ${colors.text}; font-weight: 600;">
                      ${data.newStatus.toUpperCase()}
                    </td>
                  </tr>
                </table>
              </div>

              <!-- Order Info -->
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f9fafb; border-radius: 6px; border: 1px solid #e5e7eb;">
                <tr>
                  <td style="padding: 12px 20px; border-bottom: 1px solid #e5e7eb;">
                    <span style="font-size: 13px; color: #6b7280;">Order Number</span>
                  </td>
                  <td style="padding: 12px 20px; border-bottom: 1px solid #e5e7eb; text-align: right;">
                    <span style="font-size: 13px; color: #374151; font-weight: 600; font-family: monospace;">#${data.orderId}</span>
                  </td>
                </tr>
                <tr>
                  <td style="padding: 12px 20px;">
                    <span style="font-size: 13px; color: #6b7280;">Updated At</span>
                  </td>
                  <td style="padding: 12px 20px; text-align: right;">
                    <span style="font-size: 13px; color: #374151;">${data.updatedAt}</span>
                  </td>
                </tr>
              </table>
            </td>
          </tr>

          <!-- Tracking -->
          ${trackingSection}

          <!-- Footer -->
          <tr>
            <td style="background-color: #f9fafb; padding: 24px 40px; border-radius: 0 0 8px 8px; border-top: 1px solid #e5e7eb;">
              <p style="margin: 0; font-size: 12px; color: #9ca3af; text-align: center; line-height: 1.6;">
                You are receiving this email because you placed an order with us.<br>
                If you have any questions, please contact our support team.<br>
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

export function renderOrderCancellation(data: OrderStatusUpdateData): string {
  return renderOrderStatusUpdate({
    ...data,
    newStatus: 'cancelled',
    statusMessage:
      data.statusMessage ||
      `Your order #${data.orderId} has been cancelled. If you did not request this cancellation, please contact our support team immediately.`,
  });
}
