import { INestApplication, ValidationPipe } from '@nestjs/common';

/** Settings the real server and the tests share. */
export function configureApp(app: INestApplication): void {
  app.enableShutdownHooks();
  app.useGlobalPipes(
    new ValidationPipe({
      whitelist: true,
      forbidNonWhitelisted: true,
      transform: true,
    }),
  );
}
