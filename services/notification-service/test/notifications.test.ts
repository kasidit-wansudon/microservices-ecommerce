import { readFileSync } from 'fs';
import { join } from 'path';
import { ConsumeMessage } from 'amqplib';
import { EventConsumer } from '../src/consumers/event-consumer';
import {
  handleOrderCancelled,
  handleOrderConfirmed,
  handleOrderUpdated,
  OrderEvent,
} from '../src/consumers/order-consumer';
import {
  handlePaymentFailed,
  handlePaymentSucceeded,
  PaymentEvent,
} from '../src/consumers/payment-consumer';
import { emailService } from '../src/services/email-service';

const contract = <T>(name: string): T =>
  JSON.parse(readFileSync(join(__dirname, '../../../contracts', name), 'utf8')) as T;

const sendEmail = jest.spyOn(emailService, 'sendEmail').mockResolvedValue();
const lastMail = () => {
  const [to, subject, html] = sendEmail.mock.calls[sendEmail.mock.calls.length - 1];
  return { to, subject, html };
};

beforeEach(() => sendEmail.mockClear());

// The Go services test that they send exactly these files.
describe('events of the other services', () => {
  const order = contract<OrderEvent>('order-event.json');
  const payment = contract<PaymentEvent>('payment-event.json');

  it.each([
    ['order confirmed', () => handleOrderConfirmed(order), ['Lamp', '$32.99', '10110']],
    ['order updated', () => handleOrderUpdated(order), ['CONFIRMED', 'CANCELLED']],
    ['order cancelled', () => handleOrderCancelled(order), ['Reason: cancelled on request']],
    ['payment succeeded', () => handlePaymentSucceeded(payment), ['USD $32.99', 'Card']],
    ['payment failed', () => handlePaymentFailed(payment), ['Your card was declined.']],
  ])('%s makes a complete e-mail', async (_name, handle, texts) => {
    await handle();
    const mail = lastMail();
    expect(mail.to).toBe('ana@example.com');
    expect(mail.subject).toContain(order.orderId);
    expect(mail.html).toContain('Hi Ana');
    texts.forEach((text) => expect(mail.html).toContain(text));
    expect(mail.html).not.toMatch(/undefined|NaN|null/);
  });

  it('does not let a name inject HTML', async () => {
    await handleOrderConfirmed({
      ...order,
      customerName: '<img src=x onerror=alert(1)>',
      items: [{ name: '"><a href="https://evil.example">', quantity: 1, price: 1 }],
    });
    expect(lastMail().html).not.toContain('<img');
    expect(lastMail().html).not.toContain('<a href');
  });
});

describe('delivery', () => {
  const message = (body: string, retries?: number) =>
    ({
      content: Buffer.from(body),
      fields: {},
      properties: { headers: retries === undefined ? undefined : { 'x-retry-count': retries } },
    }) as unknown as ConsumeMessage;

  const run = async (msg: ConsumeMessage, handler: () => Promise<void>) => {
    const channel = { ack: jest.fn(), nack: jest.fn(), sendToQueue: jest.fn() };
    await new EventConsumer('test', {}, 0).handleMessage(channel, 'queue', msg, handler);
    return channel;
  };
  const fail = () => Promise.reject(new Error('SMTP is down'));

  it('acknowledges what was handled', async () => {
    const channel = await run(message('{}'), () => Promise.resolve());
    expect(channel.ack).toHaveBeenCalledTimes(1);
    expect(channel.sendToQueue).not.toHaveBeenCalled();
  });

  it('retries in its own queue and counts', async () => {
    const channel = await run(message('{}', 1), fail);
    expect(channel.sendToQueue).toHaveBeenCalledWith(
      'queue',
      expect.any(Buffer),
      expect.objectContaining({ headers: { 'x-retry-count': 2 } })
    );
    expect(channel.ack).toHaveBeenCalledTimes(1);
    expect(channel.nack).not.toHaveBeenCalled(); // not in the dead letter queue as well
  });

  it('gives up after three retries', async () => {
    const channel = await run(message('{}', 3), fail);
    expect(channel.nack).toHaveBeenCalledWith(expect.anything(), false, false);
    expect(channel.sendToQueue).not.toHaveBeenCalled();
  });

  it('does not die from a broken message', async () => {
    const channel = await run(message('not json'), () => Promise.resolve());
    expect(channel.sendToQueue).toHaveBeenCalledTimes(1);
  });
});
