package main

import (
	"database/sql" //Go 标准库，提供统一的数据库操作接口
	"fmt"
	"time"
)

//database/sql 只提供了一套通用的数据库操作接口（如 sql.Open, db.Query 等），它不包含任何具体数据库的实现代码。
//具体的数据库（如 MySQL, PostgreSQL, SQLite）由第三方提供。
//你的业务代码只需要依赖标准的 database/sql 接口，而不需要去关心底层的 MySQL 驱动具体是怎么写的。只要在 main 函数或初始化阶段“偷偷”把驱动引进来即可。
//它的作用是将自己（MySQL 驱动）注册到 Go 标准库 database/sql 的全局驱动管理器中。
//如果不导入这个包，database/sql 根本不知道 "mysql" 这个驱动是什么。
//通过匿名导入，虽然你的代码里没有直接调用这个包的任何函数或变量，但它在幕后悄悄完成了“注册”工作。
import (
	_ "github.com/go-sql-driver/mysql" //_表示匿名导入.
	// 我只是要让这个包执行它的 `init()` 注册逻辑，代码里不会直接调用这个包里面的任何函数,避免报 `imported and not used`（导入了但是没使用）编译错误
)

var db *sql.DB

// sql.DB：数据库连接池，负责管理数据库连接。db 不是一条具体的数据库连接，而是一个数据库连接池对象。连接池可以管理多条数据库连接，按需分配和回收。
func initMySQL() (err error) {
	//DSN:Data Source Name，数据源名称
	dsn := "root:123456@tcp(127.0.0.1:3306)/sql_demo"
	//初始化全局的db变量
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		panic(err)
		//`sql.Open` 失败一般是：DSN 格式写错、驱动注册失败。
		//这种属于程序启动的致命错误，这个函数已经没法继续干活了，也没必要把错误返回给 main 去处理，直接 `panic` 终止程序。
	}
	//尝试与数据库建立连接,检验dsn是否正确
	err = db.Ping()
	if err != nil {
		fmt.Printf("connect to db failed,err:%v\n:", err)
		return
	}
	//数据要根据业务具体情况确定
	db.SetConnMaxLifetime(time.Minute * 3) //连接存活的最大时间，一条连接从创建开始，最多活 3 分钟；到点了，哪怕它是空闲的，也会被销毁。
	db.SetMaxOpenConns(200)                //最大连接，数业务请求来了：优先拿空闲连接；没有空闲就新建连接，直到达到 200 上限。
	db.SetMaxIdleConns(10)                 //最大空闲连接（已经和 MySQL 连上、当前没有在跑 SQL，静静躺在池子里待命的连接）数，连接池里，
	//当业务峰值过去，大量连接归还回池子： 如果空闲连接数量 > 10，多余的空闲连接会被直接关闭、释放 TCP，保留的空闲连接最多放 10 个。
	return
}

type user struct {
	id   int
	age  int
	name string
}

// 查询单条数据示例
func queryRowDemo() {
	sqlStr := "select id, name, age from user where id=?"
	var u user
	// 非常重要：确保QueryRow之后调用Scan方法，否则持有的数据库链接不会被释放

	//row := db.QueryRow(sqlStr, 1) //先查询出来id=1的一行数据
	//没有Scan操作，就阻塞在这里，db.SetMaxOpenConns(1)最大连接为1，id=1，用了却不释放，row = db.QueryRow(sqlStr, 2)id=2没法用。

	//row.Scan(&u.id, &u.name, &u.age) //Scan()把数据库查询结果赋值给 Go 变量
	err := db.QueryRow(sqlStr, 1).Scan(&u.id, &u.name, &u.age) //这样写安全
	//正常调用 Scan() 后，结果集会被关闭，不需要另外调用 Close()。
	if err != nil {
		fmt.Printf("scan failed, err:%v\n", err)
		return
	}
	fmt.Printf("id:%d name:%s age:%d\n", u.id, u.name, u.age)
}

// 查询多条数据示例
func queryMultiRowDemo() {
	sqlStr := "select id, name, age from user where id > ?"
	rows, err := db.Query(sqlStr, 0)
	if err != nil {
		fmt.Printf("query failed, err:%v\n", err)
		return
	}
	// 非常重要: 关闭rows释放持有的数据库链接,如果没有正确关闭结果集，就可能影响后续数据库操作。
	defer rows.Close()

	// 循环读取结果集中的数据
	for rows.Next() { //每调用一次 Next()，就尝试移动到下一行。
		var u user
		//确保QueryRow之后调用Scan方法，否则持有的数据库链接不会被释放
		err := rows.Scan(&u.id, &u.name, &u.age)
		if err != nil {
			fmt.Printf("scan failed, err:%v\n", err)
			return
		}
		fmt.Printf("id:%d name:%s age:%d\n", u.id, u.name, u.age)
	}
}

// 插入数据
func insertRowDemo() {
	sqlStr := "insert into user(name, age) values (?,?)"
	ret, err := db.Exec(sqlStr, "lisi", 28)
	if err != nil {
		fmt.Printf("insert failed, err:%v\n", err)
		return
	}
	var theID int64
	theID, err = ret.LastInsertId() // 新插入数据的idl,自增主键，不会重用已删除的id
	if err != nil {
		fmt.Printf("get lastinsert ID failed, err:%v\n", err)
		return
	}
	fmt.Printf("insert success, the id is %d.\n", theID)
}

// 更新数据
func updateRowDemo() {
	sqlStr := "update user set age=? where id = ?"
	//更新操作
	ret, err := db.Exec(sqlStr, 39, 3)
	if err != nil {
		fmt.Printf("update failed, err:%v\n", err)
		return
	}
	var n int64
	n, err = ret.RowsAffected() // 操作影响的行数
	if err != nil {
		fmt.Printf("get RowsAffected failed, err:%v\n", err)
		return
	}
	fmt.Printf("update success, affected rows:%d\n", n)
}

// 删除数据
func deleteRowDemo() {
	sqlStr := "delete from user where id = ?"
	ret, err := db.Exec(sqlStr, 2)
	if err != nil {
		fmt.Printf("delete failed, err:%v\n", err)
		return
	}
	var n int64
	n, err = ret.RowsAffected() // 操作影响的行数
	if err != nil {
		fmt.Printf("get RowsAffected failed, err:%v\n", err)
		return
	}
	fmt.Printf("delete success, affected rows:%d\n", n)
}

// 预处理查询示例，批量执行同一条SQL语句，可以提高执行效率
func prepareQueryDemo() {
	sqlStr := "select id, name, age from user where id > ?"
	//这里的 Prepare() 是创建一个可以重复执行的预处理语句对象。
	//这样就可以重复使用同一个 SQL 模板，只需要更换参数。
	stmt, err := db.Prepare(sqlStr)
	if err != nil {
		fmt.Printf("prepare failed, err:%v\n", err)
		return
	}
	defer stmt.Close()

	var rows *sql.Rows
	rows, err = stmt.Query(0) //id>0
	if err != nil {
		fmt.Printf("query failed, err:%v\n", err)
		return
	}
	defer rows.Close()

	// 循环读取结果集中的数据
	for rows.Next() {
		var u user
		err := rows.Scan(&u.id, &u.name, &u.age)
		if err != nil {
			fmt.Printf("scan failed, err:%v\n", err)
			return
		}
		fmt.Printf("id:%d name:%s age:%d\n", u.id, u.name, u.age)
	}
}

// 预处理插入示例，批量执行同一条SQL语句，可以提高执行效率
func prepareInsertDemo() {
	sqlStr := "insert into user(name, age) values (?,?)"
	//这里的 Prepare() 是创建一个可以重复执行的预处理语句对象。
	//这样就可以重复使用同一个 SQL 模板，只需要更换参数。
	stmt, err := db.Prepare(sqlStr)
	if err != nil {
		fmt.Printf("prepare failed, err:%v\n", err)
		return
	}
	defer stmt.Close()

	_, err = stmt.Exec("小王子", 18)
	if err != nil {
		fmt.Printf("insert failed, err:%v\n", err)
		return
	}

	_, err = stmt.Exec("沙河娜扎", 18)
	if err != nil {
		fmt.Printf("insert failed, err:%v\n", err)
		return
	}
	fmt.Println("insert success.")
}

// sql注入示例
func sqlInjectDemo(name string) {
	//fmt.Sprintf()把用户输入直接拼接进 SQL 语句。
	sqlStr := fmt.Sprintf("select id, name, age from user where name='%s'", name)
	fmt.Printf("SQL:%s\n", sqlStr)
	var u user
	//但如果有人输入： xxx' OR 1=1#
	//拼接之后就可能变成：
	//SELECT id, name, age FROM user WHERE name='xxx' OR 1=1#';
	//- OR 表示或者。
	//- 1=1 永远成立。
	//- # 在 MySQL 中表示注释，后面的内容被忽略。
	//原本想查询某个用户名，现在却改变了 SQL 的查询逻辑。

	err := db.QueryRow(sqlStr).Scan(&u.id, &u.name, &u.age)
	if err != nil {
		fmt.Printf("exec failed, err:%v\n", err)
		return
	}
	fmt.Printf("user:%#v\n", u)
}

// 事务操作示例
func transactionDemo() {
	tx, err := db.Begin() // 开启事务
	//`db`：连接池对象，每次 db.Exec 可能拿不同连接，互相独立，不在事务里
	//`tx`：单次事务对象，绑定固定一条连接，里面所有 SQL 属于同一个事务
	//开启事务后，事务中的所有 SQL 都应该使用 tx，而不是 db。
	//`db.Begin()` 成功的时候，会从连接池拿一条数据库连接，包装成`*sql.Tx`事务对象返回Go Package...
	if err != nil {
		if tx != nil {
			tx.Rollback() // 回滚。本质是：释放这条已经拿到手的数据库连接，放弃开启事务，不做任何数据修改。
		}
		fmt.Printf("begin trans failed, err:%v\n", err)
		return
	}

	sqlStr1 := "Update user set age=30 where id=?"
	//更新操作
	ret1, err := tx.Exec(sqlStr1, 2)
	if err != nil {
		tx.Rollback() // 回滚。撤销当前事务（tx）里面，到目前为止已经执行成功的所有 SQL 对数据库的修改，同时关闭这个事务，把绑定的连接归还连接池
		fmt.Printf("exec sql1 failed, err:%v\n", err)
		return
	}

	affRow1, err := ret1.RowsAffected()
	if err != nil {
		tx.Rollback() // 回滚
		fmt.Printf("exec ret1.RowsAffected() failed, err:%v\n", err)
		return
	}

	sqlStr2 := "Update user set age=40 where id=?"
	ret2, err := tx.Exec(sqlStr2, 3)
	if err != nil {
		tx.Rollback() // 回滚
		fmt.Printf("exec sql2 failed, err:%v\n", err)
		return
	}

	affRow2, err := ret2.RowsAffected()
	if err != nil {
		tx.Rollback() // 回滚
		fmt.Printf("exec ret2.RowsAffected() failed, err:%v\n", err)
		return
	}

	//当affRow1==1 && affRow2==1
	if affRow1 == 1 && affRow2 == 1 {
		fmt.Println("事务提交了...")
		err = tx.Commit() // 提交事务
	} else {
		err = tx.Rollback()
		fmt.Println("事务回滚了...")
	}

}

// 这份代码就是 Go 原生 SQL 操作
func main() {
	if err := initMySQL(); err != nil {
		fmt.Printf("connect to db failed,err:%v\n:", err)
	}
	//Close销毁连接池，断开所有数据库 TCP 连接，释放系统资源；
	//要写在err判断的下面
	defer db.Close()
	fmt.Println("connect to db success")
	//db.xx() 去使用数据库操作
	queryRowDemo()      //id:1 name:qq age:18
	queryMultiRowDemo() //id:1 name:qq age:18 id:2 name:ww age:19
	updateRowDemo()
	//deleteRowDemo()
	//insertRowDemo()
	//prepareQueryDemo()
	//prepareInsertDemo()
	//sqlInjectDemo("xxx' or 1=1#")
	transactionDemo()
	//事务回滚了...,affRow1=0&&affRow2=1 ==false,事务没有执行。数据库中，affRow2对应的操作没有执行
	fmt.Println("查询结束了")
}

//对比		原生 SQL				GORM
//使用方式	手动编写 SQL			使用 Go 结构体和方法
//查询		db.Query()			db.Find()
//插入		db.Exec()			db.Create()
//更新		db.Exec()			db.Updates()
//删除		db.Exec()			db.Delete()
//事务		db.Begin()			db.Transaction()
//SQL 控制	更直接				ORM 自动处理很多操作

//操作			是否需要 Close()	原因
//db.Query()	需要	返回 		*sql.Rows,不会因为调用 Scan() 就关闭整个结果集
//tx.Query()	需要	返回 		*sql.Rows,不会因为调用 Scan() 就关闭整个结果集
//stmt.Query()	需要	返回 		*sql.Rows,不会因为调用 Scan() 就关闭整个结果集
//db.QueryRow()	不需要手动关闭		调用 Scan() 后自动关闭

//db.Query()：从连接池获取连接，执行查询。
//rows.Next()：逐行读取查询结果。
//rows.Scan()：获取当前行的数据。
//rows.Close()：关闭结果集，释放相关资源，连接可以归还连接池。
