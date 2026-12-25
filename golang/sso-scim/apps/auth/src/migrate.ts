import { getMigrations } from "better-auth/db/migration";

import { auth, pool } from "./auth.js";

// Better Auth compares its config with the database and creates what is missing.
// Run it again after adding a plugin.
const { toBeCreated, toBeAdded, runMigrations } = await getMigrations(auth.options);

await runMigrations();
await pool.end();

const tables = [...toBeCreated, ...toBeAdded].map(({ table }) => table);
console.log(tables.length > 0 ? `migrated: ${tables.join(", ")}` : "nothing to migrate");
