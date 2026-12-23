using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace Shop.Orders
{
    /// <summary>
    /// 下单和查单，见 <see cref="Order"/>。
    /// </summary>
    /// <param name="store">订单存在哪</param>
    public sealed class OrderService
    {
        private const int MaxLines = 100;
        private readonly Dictionary<int, Order> _orders = new();

        public event EventHandler<Order>? Created;

        public int Count => _orders.Count;

        [Obsolete("用 AddAsync")]
        public void Add(Order order) => _orders[order.Id] = order;

        // 超过上限就报错
        public async Task<bool> AddAsync(Order order, string? note = null)
        {
            if (order.Lines.Count > MaxLines)
            {
                throw new ArgumentException($"最多 {MaxLines} 行，现在 {order.Lines.Count}");
            }
            await Task.Delay(10);
            foreach (var line in order.Lines.Where(l => l.Price > 1.5m))
            {
                Console.WriteLine("{0}\t{1}", line.Name, note ?? "无");
            }
            Created?.Invoke(this, order);
            return true;
        }
    }

    public record Line(string Name, decimal Price);

    public class Order
    {
        public int Id { get; set; }
        public List<Line> Lines { get; } = new List<Line>();
    }
}
