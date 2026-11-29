"""Entry point: python -m shop.main. Reads the configuration, builds the app and serves it. Nothing else.

The only module of the project that touches os.environ.
"""
import os

import uvicorn

from shop.main.app import create_app
from shop.main.config import load_config

# How often the outbox relay retries what failed. A fixed operational choice, not a setting.
OUTBOX_RETRY_SECONDS = 5

if __name__ == "__main__":
    config = load_config(os.environ)  # a wrong setting stops here, before anything starts
    app = create_app(config.db_path, outbox_retry_seconds=OUTBOX_RETRY_SECONDS)
    uvicorn.run(app, host="0.0.0.0", port=config.port)  # every interface, like the other examples (a container needs it)
