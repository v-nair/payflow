from functools import lru_cache
from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    payment_service_grpc: str = "localhost:50051"
    redis_url: str = "redis://localhost:6379/0"
    secret_key: str = "your-secret-key-here"
    gateway_port: int = 8002
    environment: str = "development"
    
    # Rate limiting
    rate_limit_requests: int = 100
    rate_limit_window: int = 60
    
    class Config:
        env_file = ".env"
        case_sensitive = False


@lru_cache()
def get_settings():
    return Settings()
