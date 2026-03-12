import dotenv from 'dotenv';

dotenv.config();

export interface SmtpConfig {
  host: string;
  port: number;
  user: string;
  pass: string;
  from: string;
}

export interface Config {
  port: number;
  rabbitmqUrl: string;
  smtp: SmtpConfig;
  pushNotificationKey: string;
}

const config: Config = {
  port: parseInt(process.env.PORT || '8085', 10),
  rabbitmqUrl: process.env.RABBITMQ_URL || 'amqp://guest:guest@localhost:5672',
  smtp: {
    host: process.env.SMTP_HOST || 'localhost',
    port: parseInt(process.env.SMTP_PORT || '587', 10),
    user: process.env.SMTP_USER || '',
    pass: process.env.SMTP_PASS || '',
    from: process.env.SMTP_FROM || 'noreply@ecommerce.com',
  },
  pushNotificationKey: process.env.PUSH_NOTIFICATION_KEY || '',
};

export default config;
