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
declare const config: Config;
export default config;
