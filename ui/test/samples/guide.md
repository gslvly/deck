---
title: 使用说明
order: 3
---

# 使用说明 `v2`

打开**设置**，再点*高级*，***两样都要***。旧的写法~~已经不用了~~，见[说明书](https://example.com/doc "说明")和 <https://example.com>。

> 改之前先备份，
> 不然找不回来。

- 第一步：运行 `npm install`
- 第二步：看 ![截图](images/shot.png)
  1. 里面的小步骤
  2. 还有一步

| 名字 | 默认值 |
| --- | :---: |
| `port` | **8080** |

```ts
// 读配置
export async function load(path: string): Promise<Config> {
  return JSON.parse(await readFile(path, 'utf8'))
}
```

```bash
echo "$HOME" | grep -v root
```

## 常见问题

转义 \*不是斜体\*，换行用两个空格。

其他标题
--------

***

[文档]: https://example.com/doc
