package com.example.price;

import java.util.HashMap;
import java.util.List;
import java.util.Map;

/**
 * 价格缓存，过期了重新取。
 *
 * @param <K> 用什么查
 * @see Map
 */
public class PriceCache<K> implements AutoCloseable {
    private static final long EXPIRE_MS = 60_000L;
    private final Map<K, Double> prices = new HashMap<>();
    private boolean closed = false;

    public PriceCache() {
        super();
    }

    /**
     * 没有就给默认值。
     *
     * @param key 商品
     * @return 价格
     * @throws IllegalStateException 已经关了
     */
    @Override
    public double find(K key, double fallback) {
        if (closed) {
            throw new IllegalStateException("closed: " + key);
        }
        // 找不到不报错
        Double price = prices.get(key);
        return price == null ? fallback : price;
    }

    public int total(List<K> keys) {
        int sum = 0;
        for (K key : keys) {
            sum += (int) find(key, 0.5);
        }
        keys.forEach(k -> System.out.println("key\t" + k));
        return sum;
    }

    @Override
    public void close() {
        this.closed = true;
    }

    enum Level { LOW, HIGH }
}
