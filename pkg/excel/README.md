# Excel 导入导出

包路径为 `adv/pkg/excel`。每次读写一个工作表，适用于以文本交换数据的 `.xlsx` 文件。调用方负责关闭传入的文件。

```go
func example() error {
    var buf bytes.Buffer
    err := excel.Export(&buf, excel.Table{
        Sheet:   "账户需求",
        Headers: []string{"需求单号", "账户编号", "备注"},
        Rows: [][]string{
            {"DEMO-001", "001", "测试"},
            {"DEMO-002", "002", ""},
        },
    })
    if err != nil {
        return err
    }

    table, err := excel.Import(&buf, "账户需求")
    if err != nil {
        return err
    }
    fmt.Println(table.Headers, table.Rows)
    return nil
}
```

- `Export(w, table)` 接受 `io.Writer`。工作表名留空时使用 `Sheet1`。首行加粗并冻结。所有值均按文本写入，保留前导零，公式字符串也按文本保存。
- `Import(r, sheet)` 接受 `io.Reader`。工作表名留空时读取第一张表。读取单元格显示值，不重新计算公式。原文件中已经丢失的编号精度无法恢复。
- 第一行作为表头，去除首尾空白后检查空名与重名。保留原始列名和列顺序。导入时跳过空行，行尾缺失的值补为空字符串。数据超出表头列数时会返回行号。
- 导入限制为文件 32 MiB、解压后 128 MiB、补齐后 200 万个数据单元格。业务层负责校验必需列、类型和权限，并决定是否写入数据库。
