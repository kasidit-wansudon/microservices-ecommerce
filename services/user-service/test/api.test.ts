import { INestApplication } from '@nestjs/common';
import { Test } from '@nestjs/testing';
import { randomUUID } from 'crypto';
import request from 'supertest';
import { AppModule } from '../src/app.module';
import { configureApp } from '../src/app.setup';

// Needs an empty PostgreSQL database: TEST_DATABASE=1 plus the DATABASE_* variables.
const describeWithDatabase = process.env.TEST_DATABASE ? describe : describe.skip;

describeWithDatabase('HTTP API', () => {
  const admin = { email: `${randomUUID()}@example.com`, password: 'admin password' };
  const ana = { email: `${randomUUID()}@Example.com`, password: 'long enough', firstName: 'Ana', lastName: 'Li' };
  let app: INestApplication;
  const http = () => request(app.getHttpServer());

  beforeAll(async () => {
    process.env.JWT_SECRET = 'access';
    process.env.JWT_REFRESH_SECRET = 'refresh';
    process.env.ADMIN_EMAIL = admin.email;
    process.env.ADMIN_PASSWORD = admin.password;
    const module = await Test.createTestingModule({ imports: [AppModule] }).compile();
    app = module.createNestApplication();
    configureApp(app);
    await app.init();
  });
  afterAll(() => app.close());

  it('registers once, whatever the spelling of the address', async () => {
    const results = await Promise.all([1, 2, 3].map(() => http().post('/api/v1/auth/register').send(ana)));
    expect(results.map((r) => r.status).sort()).toEqual([201, 409, 409]);
    await http()
      .post('/api/v1/auth/register')
      .send({ ...ana, email: ana.email.toUpperCase() })
      .expect(409);
  });

  it('does not let anybody register as administrator', async () => {
    await http()
      .post('/api/v1/auth/register')
      .send({ ...ana, email: `${randomUUID()}@example.com`, role: 'admin' })
      .expect(400);
  });

  it('shows and changes the own profile, never the password', async () => {
    const { body } = await http().post('/api/v1/auth/login').send({ email: ana.email, password: ana.password });
    const auth = { Authorization: `Bearer ${body.accessToken}` };
    await http().get('/api/v1/users/profile').expect(401);
    await http().put('/api/v1/users/profile').set(auth).send({ phone: '123' }).expect(200);
    const profile = await http().get('/api/v1/users/profile').set(auth).expect(200);
    expect(profile.body).toMatchObject({ email: ana.email.toLowerCase(), phone: '123', role: 'user' });
    expect(profile.body).not.toHaveProperty('password');
    await http().get(`/api/v1/users/${body.user.id}`).set(auth).expect(403);
  });

  it('refuses values that cannot be stored', async () => {
    const { body } = await http().post('/api/v1/auth/login').send({ email: ana.email, password: ana.password });
    const auth = { Authorization: `Bearer ${body.accessToken}` };
    for (const change of [{ firstName: null }, { lastName: '' }, { firstName: 'a\u0000b' }, { phone: '\u0000' }]) {
      await http().put('/api/v1/users/profile').set(auth).send(change).expect(400);
    }
    await http()
      .post('/api/v1/auth/register')
      .send({ ...ana, email: `${randomUUID()}@example.com`, firstName: 'a\u0000b' })
      .expect(400);
    const profile = await http().get('/api/v1/users/profile').set(auth).expect(200);
    expect(profile.body).toMatchObject({ firstName: 'Ana', lastName: 'Li', phone: '123' });
  });

  it('creates the administrator, who may look at users', async () => {
    const { body } = await http().post('/api/v1/auth/login').send(admin);
    expect(body.user.role).toBe('admin');
    const auth = { Authorization: `Bearer ${body.accessToken}` };
    await http().get(`/api/v1/users/${body.user.id}`).set(auth).expect(200);
    await http().get('/api/v1/users/not-a-uuid').set(auth).expect(400);
    await http().get(`/api/v1/users/${randomUUID()}`).set(auth).expect(404);
  });
});
