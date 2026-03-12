"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.emailService = exports.EmailService = void 0;
const nodemailer_1 = __importDefault(require("nodemailer"));
const config_1 = __importDefault(require("../config"));
const logger_1 = require("../logger");
const logger = (0, logger_1.createLogger)('EmailService');
class EmailService {
    constructor() {
        this.transporter = null;
        this.isConfigured = false;
        this.initialize();
    }
    initialize() {
        const { host, port, user, pass } = config_1.default.smtp;
        if (!user || !pass) {
            logger.warn('SMTP credentials not configured. Emails will be logged instead of sent.');
            this.isConfigured = false;
            return;
        }
        try {
            this.transporter = nodemailer_1.default.createTransport({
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
        }
        catch (error) {
            logger.error('Failed to initialize SMTP transport', { error });
            this.isConfigured = false;
        }
    }
    async sendEmail(to, subject, html) {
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
                from: config_1.default.smtp.from,
                to,
                subject,
                html,
            });
            logger.info('Email sent successfully', {
                messageId: info.messageId,
                to,
                subject,
            });
        }
        catch (error) {
            logger.error('Failed to send email', {
                to,
                subject,
                error: error instanceof Error ? error.message : String(error),
            });
            throw error;
        }
    }
    async verifyConnection() {
        if (!this.isConfigured || !this.transporter) {
            logger.warn('SMTP not configured, skipping connection verification');
            return false;
        }
        try {
            await this.transporter.verify();
            logger.info('SMTP connection verified successfully');
            return true;
        }
        catch (error) {
            logger.error('SMTP connection verification failed', { error });
            return false;
        }
    }
}
exports.EmailService = EmailService;
exports.emailService = new EmailService();
//# sourceMappingURL=email-service.js.map