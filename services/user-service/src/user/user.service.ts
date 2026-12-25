import {
  BadRequestException,
  Injectable,
  NotFoundException,
  ConflictException,
} from '@nestjs/common';
import { InjectRepository } from '@nestjs/typeorm';
import { QueryFailedError, Repository } from 'typeorm';
import { User, UserRole } from './user.entity';
import { CreateUserDto } from './dto/create-user.dto';
import { UpdateUserDto } from './dto/update-user.dto';

const UNIQUE_VIOLATION = '23505';
const INVALID_DATA = /^22/; // for example a zero byte in a text

@Injectable()
export class UserService {
  constructor(
    @InjectRepository(User)
    private readonly userRepository: Repository<User>,
  ) {}

  async createUser(createUserDto: CreateUserDto, role = UserRole.USER): Promise<User> {
    return this.save(this.userRepository.create({ ...createUserDto, role }));
  }

  async findByEmail(email: string): Promise<User | null> {
    return this.userRepository.findOne({ where: { email } });
  }

  async findById(id: string): Promise<User> {
    const user = await this.userRepository.findOne({ where: { id } });
    if (!user) {
      throw new NotFoundException(`User with ID ${id} not found`);
    }
    return user;
  }

  async updateProfile(id: string, updateUserDto: UpdateUserDto): Promise<User> {
    const user = await this.findById(id);
    Object.assign(user, updateUserDto);
    return this.save(user);
  }

  async listUsers(): Promise<User[]> {
    return this.userRepository.find();
  }

  private async save(user: User): Promise<User> {
    try {
      return await this.userRepository.save(user);
    } catch (error) {
      const code = error instanceof QueryFailedError ? error.driverError?.code : undefined;
      // The unique index decides, also when two requests arrive together.
      if (code === UNIQUE_VIOLATION) {
        throw new ConflictException('User with this email already exists');
      }
      if (INVALID_DATA.test(code)) {
        throw new BadRequestException('a value contains invalid characters');
      }
      throw error;
    }
  }
}
