<?php

namespace App\Pages;

use App\Models\Order;

const PAGE_SIZE = 20;

/**
 * 订单列表。
 *
 * @param int $page 第几页
 * @return Order[]
 */
function orders(int $page = 1, ?string $status = null): array
{
    // 状态不填就全要
    $query = Order::query()->where('deleted', false);
    if ($status !== null) {
        $query->where("status", $status);
    }
    foreach ($query->get() as $i => $order) {
        $order->title = "第 {$i} 单：$order->name\n";
    }
    return $query->limit(PAGE_SIZE)->offset(($page - 1) * 20)->get();
}

abstract class Page
{
    private float $rate = 0.5;

    public function __construct(protected string $title)
    {
        $this->title = trim($title);
    }

    public static function make(): static
    {
        return new static('订单');
    }
}

$list = orders((int) ($_GET['page'] ?? 1));
?>
<!DOCTYPE html>
<html lang="zh">
<head>
  <title><?= htmlspecialchars('订单') ?></title>
  <style>
    .order { color: #333; margin: 8px; }
  </style>
</head>
<body>
  <!-- 没有单子时的提示 -->
  <?php if (count($list) === 0): ?>
    <p class="empty">还没有订单</p>
  <?php else: ?>
    <?php foreach ($list as $order): ?>
      <div class="order" id="order-<?= $order->id ?>"><?php echo $order->title; ?></div>
    <?php endforeach; ?>
  <?php endif; ?>
  <script>
    const count = document.querySelectorAll('.order').length
    console.log(count)
  </script>
</body>
</html>
