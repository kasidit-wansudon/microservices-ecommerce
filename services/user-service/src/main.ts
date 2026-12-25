import { NestFactory } from '@nestjs/core';
import { AppModule } from './app.module';
import { configureApp } from './app.setup';

async function bootstrap() {
  const app = await NestFactory.create(AppModule);
  configureApp(app);

  const port = process.env.PORT || 8084;
  await app.listen(port);
  console.log(`User service is running on port ${port}`);
}
void bootstrap();
