# Copier

[English](README.md) | 简体中文

我是一个复制器，能把一个值里的所有东西复制到另一个值里。

[![test status](https://github.com/jinzhu/copier/workflows/tests/badge.svg?branch=master "test status")](https://github.com/jinzhu/copier/actions)

## 主要特性

- 按名称匹配，支持字段到字段、方法到字段的复制
- 支持的复制方式：
  - 切片到切片
  - 结构体到切片
  - map 到 map
- 通过 tag 控制字段：
  - `copier:"must"`：强制必须复制该字段
  - `copier:"override"`：即使设置了 `IgnoreEmpty` 也覆盖该字段
  - `copier:"-"`：不复制该字段

## 快速开始

### 安装

Copier 需要 Go 1.26 及以上版本。用 go get 安装：

```bash
go get -u github.com/jinzhu/copier
```

## 基本用法

在代码中导入 Copier：

```go
import "github.com/jinzhu/copier"
```

### 基本复制

```go
type User struct {
	Name string
	Role string
	Age  int32
}

func (user *User) DoubleAge() int32 {
	return 2 * user.Age
}

type Employee struct {
	Name      string
	Age       int32
	DoubleAge int32
	SuperRole string
}

func (employee *Employee) Role(role string) {
	employee.SuperRole = "Super " + role
}

func main() {
	user := User{Name: "Jinzhu", Age: 18, Role: "Admin"}
	employee := Employee{}

	copier.Copy(&employee, &user)
	fmt.Printf("%#v\n", employee)
	// 输出: Employee{Name:"Jinzhu", Age:18, DoubleAge:36, SuperRole:"Super Admin"}
}
```

### 复制出一个新值

`CopyTo` 直接返回复制结果，不需要事先准备目标变量。如果 `T` 是指针类型，会自动分配它指向的值。

```go
employee, err := copier.CopyTo[Employee](&user)
employees, err := copier.CopyToWithOption[[]*Employee](users, copier.Option{DeepCopy: true})
```

### 错误处理

嵌套值内部出的错会包装成 `*copier.FieldError`，它的 `Path` 字段指出复制在哪里失败。`errors.Is` 和 `errors.As` 可以穿过它拿到原始错误，比如你的 `TypeConverter` 返回的错误。

```go
err := copier.CopyWithOption(&dst, &src, opt)
var fe *copier.FieldError
if errors.As(err, &fe) {
	fmt.Println(fe.Path) // Orders[3].Address.City
}
```

## Tag 用法示例

### `copier:"-"`：忽略字段

打了 `copier:"-"` 的字段在复制时会被跳过。

```go
type Source struct {
    Name   string
    Secret string // 不希望被复制
}

type Target struct {
    Name   string
    Secret string `copier:"-"`
}

func main() {
    source := Source{Name: "John", Secret: "so_secret"}
    target := Target{}

    copier.Copy(&target, &source)
    fmt.Printf("Name: %s, Secret: '%s'\n", target.Name, target.Secret)
    // 输出: Name: John, Secret: ''
}
```

### `copier:"must"`：强制复制

`copier:"must"` 要求该字段必须被复制，没有复制到时会 panic 或返回错误。

```go
type MandatorySource struct {
	Identification int
}

type MandatoryTarget struct {
	ID int `copier:"must"` // 必须被复制，否则 panic 或返回错误
}

func main() {
	source := MandatorySource{}
	target := MandatoryTarget{ID: 10}

	// ID 是必须复制的字段，但源里没有对应的值，因此会 panic 或返回错误
	if err := copier.Copy(&target, &source); err != nil {
		log.Fatal(err)
	}
}
```

### `copier:"must,nopanic"`：强制复制但不 panic

与 `copier:"must"` 类似，但字段没有复制到时返回错误，而不是 panic。

```go
type SafeSource struct {
	ID string
}

type SafeTarget struct {
	Code string `copier:"must,nopanic"` // 强制复制，但不 panic
}

func main() {
	source := SafeSource{}
	target := SafeTarget{Code: "200"}

	if err := copier.Copy(&target, &source); err != nil {
		log.Fatalln("Error:", err)
	}
	// 不会 panic，但会因为必需字段缺失而返回错误
}
```

### `copier:"override"`：在 IgnoreEmpty 下仍然覆盖

打了 `copier:"override"` 的字段，即使选项里设置了 `IgnoreEmpty: true` 也会被复制，对 nil 值同样生效。

```go
type SourceWithNil struct {
    Details *string
}

type TargetOverride struct {
    Details *string `copier:"override"` // 即使源是 nil 也复制
}

func main() {
    details := "Important details"
    source := SourceWithNil{Details: nil}
    target := TargetOverride{Details: &details}

    copier.CopyWithOption(&target, &source, copier.Option{IgnoreEmpty: true})
    if target.Details == nil {
        fmt.Println("Details 字段被覆盖成了 nil")
    }
}
```

### 指定自定义字段名

源和目标的字段名不一致时，可以用 tag 指定对应的字段名。

```go
type SourceEmployee struct {
    Identifier int64
}

type TargetWorker struct {
    ID int64 `copier:"Identifier"` // 把 SourceEmployee 的 Identifier 复制到 TargetWorker 的 ID
}

func main() {
    source := SourceEmployee{Identifier: 1001}
    target := TargetWorker{}

    copier.Copy(&target, &source)
    fmt.Printf("Worker ID: %d\n", target.ID)
    // 输出: Worker ID: 1001
}
```

## 其他示例

### 从同名方法复制到字段

演示从方法复制到字段（反过来从字段复制到 setter 方法也可以）。

```go
// 沿用前面定义的 User 和 Employee

func main() {
    user := User{Name: "Jinzhu", Age: 18}
    employee := Employee{}

    copier.Copy(&employee, &user)
    fmt.Printf("DoubleAge: %d\n", employee.DoubleAge)
    // 输出: DoubleAge: 36，即方法 DoubleAge() 的返回值被复制到了字段
}
```

### 结构体复制到切片

```go
func main() {
    user := User{Name: "Jinzhu", Age: 18, Role: "Admin"}
    var employees []Employee

    copier.Copy(&employees, &user)
    fmt.Printf("%#v\n", employees)
    // 输出: []Employee{{Name: "Jinzhu", Age: 18, DoubleAge: 36, SuperRole: "Super Admin"}}
}
```

### 切片复制到切片

```go
func main() {
    users := []User{{Name: "Jinzhu", Age: 18, Role: "Admin"}, {Name: "jinzhu 2", Age: 30, Role: "Dev"}}
    var employees []Employee

    copier.Copy(&employees, &users)
    fmt.Printf("%#v\n", employees)
    // 输出: []Employee{{Name: "Jinzhu", Age: 18, DoubleAge: 36, SuperRole: "Super Admin"}, {Name: "jinzhu 2", Age: 30, DoubleAge: 60, SuperRole: "Super Dev"}}
}
```

### map 复制到 map

```go
func main() {
    map1 := map[int]int{3: 6, 4: 8}
    map2 := map[int32]int8{}

    copier.Copy(&map2, map1)
    fmt.Printf("%#v\n", map2)
    // 输出: map[int32]int8{3:6, 4:8}
}
```

## 复杂数据：含切片的嵌套结构

这个例子演示复制复杂的嵌套结构，包括结构体切片。

```go
package main

import (
	"fmt"
	"github.com/jinzhu/copier"
)

type Address struct {
	City    string
	Country string
}

type Contact struct {
	Email  string
	Phones []string
}

type Employee struct {
	Name      string
	Age       int32
	Addresses []Address
	Contact   *Contact
}

type Manager struct {
	Name            string `copier:"must"`
	Age             int32  `copier:"must,nopanic"`
	ManagedCities   []string
	Contact         *Contact `copier:"override"`
	SecondaryEmails []string
}

func main() {
	employee := Employee{
		Name: "John Doe",
		Age:  30,
		Addresses: []Address{
			{City: "New York", Country: "USA"},
			{City: "San Francisco", Country: "USA"},
		},
		Contact: nil,
	}

	manager := Manager{
		ManagedCities: []string{"Los Angeles", "Boston"},
		Contact: &Contact{
			Email:  "john.doe@example.com",
			Phones: []string{"123-456-7890", "098-765-4321"},
		}, // 设置了 override，所以会被覆盖成 nil
		SecondaryEmails: []string{"secondary@example.com"},
	}

	copier.CopyWithOption(&manager, &employee, copier.Option{IgnoreEmpty: true, DeepCopy: true})

	fmt.Printf("Manager: %#v\n", manager)
	// 输出: 包含从 Employee 复制过来的字段的 Manager，
	// 其中 Contact 被覆盖，嵌套切片是深拷贝。
}
```

## 可用的 tag

| Tag                 | 说明                                                                                  |
| ------------------- | ------------------------------------------------------------------------------------- |
| `copier:"-"`        | 复制时跳过该字段。                                                                    |
| `copier:"must"`     | 强制复制该字段；没有复制到时 panic 或返回错误。                                       |
| `copier:"nopanic"`  | 返回错误而不是 panic。`Option{NoPanic: true}` 对所有字段生效。                         |
| `copier:"override"` | 即使设置了 `IgnoreEmpty` 也复制该字段，可用于把已有值覆盖成空值。                      |
| `FieldName`         | 源和目标字段名不一致时，指定要对应的字段名。                                          |

## 性能

与 `encoding/json` 的 Marshal + Unmarshal 往返相比，用 `make bench-report` 测得（Go 1.26，Apple M1 Pro，`-count=10`，每次复制耗时的中位数）：

| 场景                    | json     | copier            | copier，`DeepCopy` |
| ----------------------- | -------- | ----------------- | ------------------ |
| 扁平结构体，7 个字段    | 1.03 µs  | 0.49 µs（−52%）   | 0.58 µs（−44%）    |
| 嵌套结构体              | 2.87 µs  | 0.56 µs（−80%）   | 2.07 µs（−28%）    |
| 1000 个结构体的切片     | 2.87 ms  | 0.90 ms（−69%）   | 2.15 ms（−25%）    |
| 100 个结构体的 map      | 81.4 µs  | 18.0 µs（−78%）   | 50.0 µs（−39%）    |

JSON 往返总是生成完整的深拷贝，所以 `DeepCopy` 那一列才是同等条件的对比；普通的 `Copy` 会与源共享切片、map 和指针。开启 `DeepCopy` 时，copier 在嵌套结构体和切片场景的分配次数比 JSON 多 15%–36%，在 map 场景两种模式都多 33%，但分配的总内存都更少。运行 `make bench-report` 可复现，报告写入 `.bench/report.txt`。

## 参与贡献

欢迎帮助改进这个项目，可以做的事情见 [http://gorm.io/contribute.html](http://gorm.io/contribute.html)。

# 作者

**jinzhu**

- <http://github.com/jinzhu>
- <wosmvp@gmail.com>
- <http://twitter.com/zhangjinzhu>

## 许可证

基于 [MIT 许可证](https://github.com/jinzhu/copier/blob/master/License) 发布。
