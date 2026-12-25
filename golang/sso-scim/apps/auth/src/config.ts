function required(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is required, see env.example`);
  }
  return value;
}

export const config = {
  port: Number(required("AUTH_PORT")),
  baseURL: required("AUTH_BASE_URL"),
  databaseURL: required("AUTH_DATABASE_URL"),
  secret: required("AUTH_SECRET"),
  apiURL: required("AUTH_API_URL"),
  mail: {
    smtpURL: required("AUTH_SMTP_URL"),
    from: required("AUTH_MAIL_FROM"),
  },
  token: {
    audience: required("AUTH_TOKEN_AUDIENCE"),
    ttl: required("AUTH_TOKEN_TTL"),
  },
};
