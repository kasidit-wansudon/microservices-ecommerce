import nodemailer, { Transporter } from 'nodemailer';
import { Logger } from 'winston';
import config from '../config';
import { createLogger } from '../logger';

const logger: Logger = createLogger('EmailService');

export class EmailService {
  private transporter: Transporter | null = null;
  private isConfigured: boolean = false;

  constructor() {
    this.initialize();
  }

  private initialize(): void {
    const { host, port, user, pass } = config.smtp;

    if (!user || !pass) {
      logger.warn(
        'SMTP credentials not configured. Emails will be logged instead of sent.'
      );
      this.isConfigured = false;
      return;
    }

    try {
      this.transporter = nodemailer.createTransport({
        host,
        port,
        secure: port === 465,
        auth: {
          user,
          pass,
        },
      });
      this.isConfigured = true;
      logger.info(`SMTP transport configured: ${host}:${port}`);
    } catch (error) {
      logger.error('Failed to initialize SMTP transport', { error });
      this.isConfigured = false;
    }
  }

  async sendEmail(to: string, subject: string, html: string): Promise<void> {
    if (!to) {
      logger.warn('No e-mail address, nothing sent', { subject });
      return;
    }

    if (!this.isConfigured || !this.transporter) {
      logger.info('Email (not sent - SMTP not configured):', {
        to,
        subject,
        htmlLength: html.length,
      });
      logger.debug('Email HTML content:', { html });
      return;
    }

    try {
      const info = await this.transporter.sendMail({
        from: config.smtp.from,
        to,
        subject,
        html,
      });

      logger.info('Email sent successfully', {
        messageId: info.messageId,
        to,
        subject,
      });
    } catch (error) {
      logger.error('Failed to send email', {
        to,
        subject,
        error: error instanceof Error ? error.message : String(error),
      });
      throw error;
    }
  }

  async verifyConnection(): Promise<boolean> {
    if (!this.isConfigured || !this.transporter) {
      logger.warn('SMTP not configured, skipping connection verification');
      return false;
    }

    try {
      await this.transporter.verify();
      logger.info('SMTP connection verified successfully');
      return true;
    } catch (error) {
      logger.error('SMTP connection verification failed', { error });
      return false;
    }
  }
}

export const emailService = new EmailService();
