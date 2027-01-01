"""Local test double for both provider aliases. No external inference calls."""

import asyncio
from typing import Literal

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field


class Turn(BaseModel):
    speaker: Literal["user", "system", "assistant"]
    text: str


class Payload(BaseModel):
    turns: list[Turn] = Field(min_length=1)


def create_app() -> FastAPI:
    app = FastAPI(title="Waypoint mock providers")

    @app.get("/health")
    async def health() -> dict[str, str]:
        return {"status": "ok"}

    @app.post("/{provider}")
    async def reply(provider: Literal["alpha", "beta"], payload: Payload):
        text = payload.turns[-1].text
        if text == "/slow":
            await asyncio.sleep(3)
        if text == "/limit":
            raise HTTPException(429, headers={"Retry-After": "5"})
        if text == "/invalid":
            return {"unexpected": True}
        return {"reply": f"{provider} received {len(payload.turns)} message(s)"}

    return app


app = create_app()
