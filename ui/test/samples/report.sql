-- 建表
CREATE TABLE IF NOT EXISTS orders (
  id BIGINT NOT NULL AUTO_INCREMENT,
  user_id INT NOT NULL,
  total DECIMAL(10,2) DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'new',
  created_at TIMESTAMP NOT NULL,
  PRIMARY KEY (id),
  CONSTRAINT fk_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

create index idx_orders_user on orders (user_id);

/* 每个用户最近一月
   花了多少 */
SELECT u.name, count(*) AS times, sum(o.total) AS spent,
       row_number() OVER (PARTITION BY u.city ORDER BY sum(o.total) DESC) AS pos
FROM users u
LEFT JOIN orders o ON o.user_id = u.id AND o.status <> 'cancelled'
WHERE u.created_at >= '2024-01-01' AND u.name LIKE '张%' AND coalesce(u.level, 0) > 3
GROUP BY u.name, u.city
HAVING count(*) > 5
ORDER BY spent DESC
LIMIT 100;

insert into `orders` (user_id, total) values (1, 9.5), (2, 20);
UPDATE orders SET status = 'done' WHERE id IN (1, 2, 3);
DROP TABLE old_orders;
