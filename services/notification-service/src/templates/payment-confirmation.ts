import { escapeHtml } from './escape';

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

export function renderPaymentConfirmation(unsafe: PaymentConfirmationData): string {
  const data = escapeHtml(unsafe);
  const maskedPayment = data.last4
    ? `${data.paymentMethod} ending in ${data.last4}`
    : data.paymentMethod;

  return `
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Payment Confirmation</title>
</head>
<body style="margin: 0; padding: 0; background-color: #f3f4f6; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f3f4f6;">
    <tr>
      <td align="center" style="padding: 40px 20px;">
        <table role="presentation" width="600" cellpadding="0" cellspacing="0" style="background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
          <!-- Header -->
          <tr>
            <td style="background-color: #059669; padding: 32px 40px; border-radius: 8px 8px 0 0; text-align: center;">
              <div style="width: 56px; height: 56px; background-color: rgba(255,255,255,0.2); border-radius: 50%; margin: 0 auto 16px; line-height: 56px; font-size: 28px;">
                &#10003;
              </div>
              <h1 style="margin: 0; color: #ffffff; font-size: 24px; font-weight: 600;">Payment Successful</h1>
              <p style="margin: 8px 0 0; color: #a7f3d0; font-size: 14px;">Your payment has been processed</p>
            </td>
          </tr>

          <!-- Payment Details -->
          <tr>
            <td style="padding: 32px 40px;">
              <p style="margin: 0 0 24px; font-size: 16px; color: #374151;">Hi ${data.customerName},</p>
              <p style="margin: 0 0 24px; font-size: 14px; color: #6b7280; line-height: 1.6;">
                Your payment has been successfully processed. Here are the details of your transaction:
              </p>

              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f9fafb; border-radius: 8px; border: 1px solid #e5e7eb;">
                <tr>
                  <td style="padding: 16px 20px; border-bottom: 1px solid #e5e7eb;">
                    <span style="font-size: 12px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px;">Amount Paid</span><br>
                    <span style="font-size: 24px; color: #059669; font-weight: 700;">${data.currency} $${data.amount.toFixed(2)}</span>
                  </td>
                </tr>
                <tr>
                  <td style="padding: 16px 20px; border-bottom: 1px solid #e5e7eb;">
                    <table role="presentation" width="100%" cellpadding="0" cellspacing="0">
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Payment ID</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; font-family: monospace; padding: 4px 0;">${data.paymentId}</td>
                      </tr>
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Order ID</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; font-family: monospace; padding: 4px 0;">#${data.orderId}</td>
                      </tr>
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Payment Method</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; padding: 4px 0;">${maskedPayment}</td>
                      </tr>
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Date</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; padding: 4px 0;">${data.transactionDate}</td>
                      </tr>
                    </table>
                  </td>
                </tr>
              </table>

              <p style="margin: 24px 0 0; font-size: 14px; color: #6b7280; line-height: 1.6;">
                A receipt for this transaction has been attached to this email. Please keep it for your records.
              </p>
            </td>
          </tr>

          <!-- Footer -->
          <tr>
            <td style="background-color: #f9fafb; padding: 24px 40px; border-radius: 0 0 8px 8px; border-top: 1px solid #e5e7eb;">
              <p style="margin: 0; font-size: 12px; color: #9ca3af; text-align: center; line-height: 1.6;">
                This is an automated payment confirmation. If you did not authorize this transaction,<br>
                please contact our support team immediately.<br>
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

export function renderPaymentFailure(unsafe: PaymentFailureData): string {
  const data = escapeHtml(unsafe);
  const maskedPayment = data.last4
    ? `${data.paymentMethod} ending in ${data.last4}`
    : data.paymentMethod;

  return `
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Payment Failed</title>
</head>
<body style="margin: 0; padding: 0; background-color: #f3f4f6; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f3f4f6;">
    <tr>
      <td align="center" style="padding: 40px 20px;">
        <table role="presentation" width="600" cellpadding="0" cellspacing="0" style="background-color: #ffffff; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1);">
          <!-- Header -->
          <tr>
            <td style="background-color: #dc2626; padding: 32px 40px; border-radius: 8px 8px 0 0; text-align: center;">
              <div style="width: 56px; height: 56px; background-color: rgba(255,255,255,0.2); border-radius: 50%; margin: 0 auto 16px; line-height: 56px; font-size: 28px;">
                &#10007;
              </div>
              <h1 style="margin: 0; color: #ffffff; font-size: 24px; font-weight: 600;">Payment Failed</h1>
              <p style="margin: 8px 0 0; color: #fecaca; font-size: 14px;">We were unable to process your payment</p>
            </td>
          </tr>

          <!-- Payment Details -->
          <tr>
            <td style="padding: 32px 40px;">
              <p style="margin: 0 0 24px; font-size: 16px; color: #374151;">Hi ${data.customerName},</p>
              <p style="margin: 0 0 24px; font-size: 14px; color: #6b7280; line-height: 1.6;">
                Unfortunately, we were unable to process your payment. Please review the details below and try again.
              </p>

              <!-- Error Banner -->
              <div style="background-color: #fef2f2; border: 1px solid #fecaca; border-radius: 6px; padding: 16px; margin-bottom: 24px;">
                <p style="margin: 0; font-size: 14px; color: #991b1b; font-weight: 600;">Reason: ${data.failureReason}</p>
              </div>

              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background-color: #f9fafb; border-radius: 8px; border: 1px solid #e5e7eb;">
                <tr>
                  <td style="padding: 16px 20px;">
                    <table role="presentation" width="100%" cellpadding="0" cellspacing="0">
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Amount</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; font-weight: 600; padding: 4px 0;">${data.currency} $${data.amount.toFixed(2)}</td>
                      </tr>
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Order ID</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; font-family: monospace; padding: 4px 0;">#${data.orderId}</td>
                      </tr>
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Payment Method</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; padding: 4px 0;">${maskedPayment}</td>
                      </tr>
                      <tr>
                        <td style="font-size: 13px; color: #6b7280; padding: 4px 0;">Date</td>
                        <td style="font-size: 13px; color: #374151; text-align: right; padding: 4px 0;">${data.transactionDate}</td>
                      </tr>
                    </table>
                  </td>
                </tr>
              </table>

              <div style="text-align: center; margin-top: 24px;">
                <p style="font-size: 14px; color: #6b7280; line-height: 1.6;">
                  Please verify your payment details and try placing your order again.<br>
                  If the problem persists, contact your bank or our support team for assistance.
                </p>
              </div>
            </td>
          </tr>

          <!-- Footer -->
          <tr>
            <td style="background-color: #f9fafb; padding: 24px 40px; border-radius: 0 0 8px 8px; border-top: 1px solid #e5e7eb;">
              <p style="margin: 0; font-size: 12px; color: #9ca3af; text-align: center; line-height: 1.6;">
                This is an automated notification. If you need help, contact our support team.<br>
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
