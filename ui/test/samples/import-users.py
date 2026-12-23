"""把一批用户从 CSV 导进来。"""
from __future__ import annotations

import csv
import logging
from dataclasses import dataclass, field
from pathlib import Path

log = logging.getLogger(__name__)
BATCH_SIZE = 200


class ImportFailed(Exception):
    pass


@dataclass
class User:
    name: str
    age: int = 0
    tags: list[str] = field(default_factory=list)

    @property
    def adult(self) -> bool:
        return self.age >= 18 and self.name != ""


def read_users(path: Path, *, skip: int = 1, **options) -> list[User]:
    # 第一行是表头
    users = []
    with path.open(encoding="utf-8") as file:
        for index, row in enumerate(csv.reader(file)):
            if index < skip or not row:
                continue
            try:
                users.append(User(row[0].strip(), int(row[1]), row[2:]))
            except (ValueError, IndexError) as error:
                raise ImportFailed(f"第 {index + 1} 行不对：{row!r}\n") from error
    return users


async def save(client, users):
    for start in range(0, len(users), BATCH_SIZE):
        batch = [u for u in users[start:start + BATCH_SIZE] if u.adult]
        await client.post("/users", json=batch, timeout=2.5)
        log.info("存了 %d 个", len(batch))
    return None


if __name__ == "__main__":
    pick = lambda user: user.age
    print(sorted(read_users(Path("users.csv")), key=pick))
