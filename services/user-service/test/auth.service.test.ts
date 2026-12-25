import { UnauthorizedException } from '@nestjs/common';
import { JwtService } from '@nestjs/jwt';
import * as bcrypt from 'bcryptjs';
import { AuthService } from '../src/auth/auth.service';
import { User, UserRole } from '../src/user/user.entity';
import { UserService } from '../src/user/user.service';

const PASSWORD = 'correct horse';
const user = {
  id: 'u1',
  email: 'ana@example.com',
  password: bcrypt.hashSync(PASSWORD, 4),
  role: UserRole.USER,
  isActive: true,
} as User;
const users = {
  findByEmail: async (email: string) => (email === user.email ? user : null),
  findById: async () => user,
} as unknown as UserService;

const jwt = new JwtService({});
const service = () => new AuthService(users, jwt);

beforeEach(() => {
  process.env.JWT_SECRET = 'access';
  process.env.JWT_REFRESH_SECRET = 'refresh';
  user.isActive = true;
});

describe('AuthService', () => {
  it('refuses to start without real secrets', () => {
    delete process.env.JWT_REFRESH_SECRET;
    expect(service).toThrow('JWT_REFRESH_SECRET is required');
    process.env.JWT_REFRESH_SECRET = 'access';
    expect(service).toThrow('must be different');
  });

  it('issues the claims the gateway reads and hides the password', async () => {
    const result = await service().login({ email: user.email, password: PASSWORD });
    const claims = jwt.verify(result.accessToken, { secret: 'access' });
    expect(claims).toMatchObject({ sub: 'u1', email: user.email, role: 'user' });
    expect(claims.exp - claims.iat).toBe(15 * 60);
    expect(result.user).not.toHaveProperty('password');
  });

  it('refreshes with a refresh token only', async () => {
    const { accessToken, refreshToken } = await service().login({ email: user.email, password: PASSWORD });
    await expect(service().refreshToken(refreshToken)).resolves.toHaveProperty('accessToken');
    await expect(service().refreshToken(accessToken)).rejects.toThrow(UnauthorizedException);
    expect(() => jwt.verify(refreshToken, { secret: 'access' })).toThrow();
  });

  it('locks out wrong passwords and disabled accounts', async () => {
    const { refreshToken } = await service().login({ email: user.email, password: PASSWORD });
    await expect(service().login({ email: user.email, password: 'wrong' })).rejects.toThrow(UnauthorizedException);
    user.isActive = false;
    await expect(service().login({ email: user.email, password: PASSWORD })).rejects.toThrow(UnauthorizedException);
    await expect(service().refreshToken(refreshToken)).rejects.toThrow(UnauthorizedException);
  });
});
