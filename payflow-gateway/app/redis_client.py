import redis.asyncio as redis
from typing import Optional, Tuple
from app.config import get_settings

redis_client: Optional[redis.Redis] = None


async def init_redis():
    global redis_client
    settings = get_settings()
    redis_client = redis.from_url(settings.redis_url, decode_responses=True)


async def close_redis():
    global redis_client
    if redis_client:
        await redis_client.close()


async def check_rate_limit(key: str, max_requests: int, window: int) -> Tuple[bool, int]:
    if not redis_client:
        return True, max_requests
    
    current = await redis_client.get(key)
    
    if not current:
        await redis_client.setex(key, window, 1)
        return True, max_requests - 1
    
    count = int(current)
    if count >= max_requests:
        ttl = await redis_client.ttl(key)
        return False, ttl
    
    await redis_client.incr(key)
    return True, max_requests - count - 1
