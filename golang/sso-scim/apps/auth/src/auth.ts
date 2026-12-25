import { betterAuth } from "better-auth";
import { jwt } from "better-auth/plugins";
import { Pool } from "pg";

import { config } from "./config.js";
import { sendMail } from "./mail.js";

export const pool = new Pool({ connectionString: config.databaseURL });

export const auth = betterAuth({
  baseURL: config.baseURL,
  secret: config.secret,
  database: pool,

  // a way to get a session before there is any SSO
  emailAndPassword: { enabled: true, requireEmailVerification: true },

  // No session until the email is verified. SSO also relies on it: it links
  // to an existing user by email only if that email is verified.
  emailVerification: {
    sendOnSignUp: true,
    // the first letter may get lost
    sendOnSignIn: true,
    sendVerificationEmail: async ({ user, url }) => {
      try {
        await sendMail(user.email, "Подтвердите email", `Чтобы подтвердить адрес, откройте ссылку:\n\n${url}\n`);
      } catch (error) {
        // the user is already created, a lost letter must not fail the sign-up
        console.error("could not send the verification email", error);
      }
    },
  },

  plugins: [
    // GET /api/auth/token swaps the session cookie for a short-lived JWT,
    // GET /api/auth/jwks publishes the keys to verify it with
    jwt({
      jwt: {
        issuer: config.baseURL,
        audience: config.token.audience,
        expirationTime: config.token.ttl,
        // the default payload is the whole user record
        definePayload: ({ user }) => ({ email: user.email, name: user.name }),
      },
    }),

    // next: organization(), sso(), scim(), one flow at a time
  ],
});
