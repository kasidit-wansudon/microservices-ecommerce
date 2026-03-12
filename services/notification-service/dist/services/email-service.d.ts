export declare class EmailService {
    private transporter;
    private isConfigured;
    constructor();
    private initialize;
    sendEmail(to: string, subject: string, html: string): Promise<void>;
    verifyConnection(): Promise<boolean>;
}
export declare const emailService: EmailService;
