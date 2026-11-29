export type LoginRequest = {
  username: string
  password: string
}

export type RegisterRequest = {
  username: string
  password: string
  email?: string
}

export type MerchantRegisterRequest = {
  username: string
  name: string
  password: string
  email: string
}

export type TokenResponse = {
  token: string
}

export type UserSession = {
  token: string
  username: string
}

export type MerchantSession = {
  token: string
  username: string
}

export type SessionAuthContextValue<TRegister> = {
  session: {
    token: string
    username: string
  } | null
  signIn: (credentials: LoginRequest) => Promise<void>
  signUp: (details: TRegister) => Promise<void>
  signOut: () => Promise<void>
  expireSession: (token: string) => boolean
}

export type UserAuthContextValue = SessionAuthContextValue<RegisterRequest>

export type MerchantAuthContextValue =
  SessionAuthContextValue<MerchantRegisterRequest>
