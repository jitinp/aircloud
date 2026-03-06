import type { FastifyReply, FastifyRequest } from "fastify";
import jwt from "jsonwebtoken";

const requesterApiKey = process.env.REQUESTER_API_KEY ?? "dev-api-key";
const nodeJwtSecret = process.env.NODE_JWT_SECRET ?? "";

export function requireRequesterApiKey(req: FastifyRequest, reply: FastifyReply): void {
  const key = req.headers["x-api-key"];
  if (typeof key !== "string" || key !== requesterApiKey) {
    reply.code(401).send({ error: "invalid API key" });
  }
}

export function validateNodeJWT(authHeader: string | undefined): boolean {
  if (!nodeJwtSecret) {
    return true;
  }
  if (!authHeader || !authHeader.startsWith("Bearer ")) {
    return false;
  }

  try {
    jwt.verify(authHeader.slice("Bearer ".length), nodeJwtSecret);
    return true;
  } catch {
    return false;
  }
}
