import { IsNotEmpty, IsOptional, IsString, ValidateIf } from 'class-validator';

// Leaving a name out keeps it. Unlike IsOptional this does not let null through.
const IfSent = () => ValidateIf((_, value) => value !== undefined);

export class UpdateUserDto {
  @IfSent()
  @IsString()
  @IsNotEmpty()
  firstName?: string;

  @IfSent()
  @IsString()
  @IsNotEmpty()
  lastName?: string;

  @IsString()
  @IsOptional()
  phone?: string;
}
