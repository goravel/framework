package tests

import (
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/database/orm"
)

func (s *QueryTestSuite) TestRelationExistence() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			withBooks := User{
				Name: "has_user_books",
				Books: []*Book{
					{Name: "has_book_published", Author: &Author{Name: "has_author"}},
					{Name: "has_book_draft"},
				},
				Roles:  []*Role{{Name: "has_role"}},
				Phones: []*Phone{{Name: "has_phone"}},
			}
			s.Nil(query.Query().Select(orm.Associations).Create(&withBooks))

			withoutBooks := User{Name: "has_user_without_books"}
			s.Nil(query.Query().Create(&withoutBooks))

			names := func(relationQuery contractsorm.Query) []string {
				var users []User
				s.Nil(relationQuery.Where("name LIKE ?", "has_user_%").Order("id").Find(&users))

				result := make([]string, 0, len(users))
				for _, user := range users {
					result = append(result, user.Name)
				}

				return result
			}
			users := func() contractsorm.Query {
				return query.Query().Model(&User{})
			}
			bookNamed := func(name string) func(contractsorm.Query) contractsorm.Query {
				return func(query contractsorm.Query) contractsorm.Query {
					return query.Where("name", name)
				}
			}

			// Has many, with and without a count.
			s.Equal([]string{"has_user_books"}, names(users().Has("Books")))
			s.Equal([]string{"has_user_books"}, names(users().Has("Books", ">=", 2)))
			s.Empty(names(users().Has("Books", ">", 2)))
			s.Equal([]string{"has_user_without_books"}, names(users().DoesntHave("Books")))

			// Constrained by a callback, and through a nested relation.
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Books", bookNamed("has_book_draft"))))
			s.Empty(names(users().WhereHas("Books", bookNamed("has_book_missing"))))
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Books", bookNamed("has_book_draft"), "=", 1)))
			s.Equal([]string{"has_user_without_books"}, names(users().WhereDoesntHave("Books", bookNamed("has_book_draft"))))
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Books.Author", func(query contractsorm.Query) contractsorm.Query {
				return query.Where("name", "has_author")
			})))

			// Many to many and polymorphic.
			s.Equal([]string{"has_user_books"}, names(users().Has("Roles")))
			s.Equal([]string{"has_user_books"}, names(users().Has("Phones")))
			s.Equal([]string{"has_user_without_books"}, names(users().DoesntHave("Phones")))
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Roles", func(query contractsorm.Query) contractsorm.Query {
				return query.Where("name", "has_role")
			})))
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Phones", func(query contractsorm.Query) contractsorm.Query {
				return query.Where("name", "has_phone")
			})))

			// An OR in the callback stays inside the condition on the parent row.
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Books", func(query contractsorm.Query) contractsorm.Query {
				return query.Where("name", "has_book_draft").OrWhere("name", "has_book_missing")
			})))
			s.Equal([]string{"has_user_books"}, names(users().WhereHas("Books", func(query contractsorm.Query) contractsorm.Query {
				return query.OrWhere("name", "has_book_draft")
			})))

			// A nested "doesn't have" negates the first relation: no book with an author.
			s.Equal([]string{"has_user_without_books"}, names(users().DoesntHave("Books.Author")))

			// Or conditions keep their place among the other conditions.
			s.Equal([]string{"has_user_books", "has_user_without_books"}, names(users().Where(func(query contractsorm.Query) contractsorm.Query {
				return query.Has("Roles").OrDoesntHave("Books")
			})))
			s.Equal([]string{"has_user_books", "has_user_without_books"}, names(users().Where(func(query contractsorm.Query) contractsorm.Query {
				return query.DoesntHave("Books").OrHas("Roles")
			})))
			s.Equal([]string{"has_user_books", "has_user_without_books"}, names(users().Where(func(query contractsorm.Query) contractsorm.Query {
				return query.DoesntHave("Books").OrWhereHas("Books", bookNamed("has_book_draft"))
			})))
			s.Equal([]string{"has_user_books", "has_user_without_books"}, names(users().Where(func(query contractsorm.Query) contractsorm.Query {
				return query.Has("Roles").OrWhereDoesntHave("Books", bookNamed("has_book_draft"))
			})))

			// Belongs to.
			count, err := query.Query().Model(&Book{}).Where("name LIKE ?", "has_book_%").WhereHas("User", func(query contractsorm.Query) contractsorm.Query {
				return query.Where("name", "has_user_books")
			}).Count()
			s.Nil(err)
			s.Equal(int64(2), count)

			// Relations on the same table: root -> child -> grandchild.
			root := Node{Name: "has_node_root"}
			s.Nil(query.Query().Create(&root))
			child := Node{Name: "has_node_child", ParentID: &root.ID}
			s.Nil(query.Query().Create(&child))
			grandchild := Node{Name: "has_node_grandchild", ParentID: &child.ID}
			s.Nil(query.Query().Create(&grandchild))

			nodeNames := func(relationQuery contractsorm.Query) []string {
				var nodes []Node
				s.Nil(relationQuery.Order("id").Find(&nodes))

				result := make([]string, 0, len(nodes))
				for _, node := range nodes {
					result = append(result, node.Name)
				}

				return result
			}
			nodes := func() contractsorm.Query {
				return query.Query().Model(&Node{})
			}

			s.Equal([]string{"has_node_root", "has_node_child"}, nodeNames(nodes().Has("Children")))
			s.Equal([]string{"has_node_child", "has_node_grandchild"}, nodeNames(nodes().Has("Parent")))
			s.Equal([]string{"has_node_grandchild"}, nodeNames(nodes().DoesntHave("Children")))
			s.Equal([]string{"has_node_root"}, nodeNames(nodes().Has("Children.Children")))
			s.Equal([]string{"has_node_root", "has_node_child"}, nodeNames(nodes().Has("Children", "=", 1)))
			s.Empty(nodeNames(nodes().Has("Children", ">", 1)))
			s.Equal([]string{"has_node_child"}, nodeNames(nodes().WhereHas("Children", func(query contractsorm.Query) contractsorm.Query {
				return query.Where("name", "has_node_grandchild")
			})))
			// A relation inside a group of the callback correlates to the alias of the children.
			s.Equal([]string{"has_node_root", "has_node_child"}, nodeNames(nodes().WhereHas("Children", func(query contractsorm.Query) contractsorm.Query {
				return query.Where(func(query contractsorm.Query) contractsorm.Query {
					return query.Has("Parent")
				})
			})))
		})
	}
}

// userWithCounts reads the users with the number of their related records.
type userWithCounts struct {
	Model
	Name       string
	Books      []*Book `gorm:"foreignKey:UserID"`
	Roles      []*Role `gorm:"many2many:role_user;joinForeignKey:UserID"`
	BooksCount int64   `gorm:"->"`
	DraftCount int64   `gorm:"->"`
	RolesCount int64   `gorm:"->"`
}

func (r *userWithCounts) TableName() string {
	return "users"
}

func (s *QueryTestSuite) TestWithCount() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			withBooks := User{
				Name:  "count_user_books",
				Books: []*Book{{Name: "count_book_published"}, {Name: "count_book_draft"}},
				Roles: []*Role{{Name: "count_role"}},
			}
			s.Nil(query.Query().Select(orm.Associations).Create(&withBooks))

			withoutBooks := User{Name: "count_user_without_books"}
			s.Nil(query.Query().Create(&withoutBooks))

			var users []userWithCounts
			s.Nil(query.Query().Model(&userWithCounts{}).
				Where("name LIKE ?", "count_user_%").
				WithCount("Books").
				WithCount("Books as draft_count", func(query contractsorm.Query) contractsorm.Query {
					return query.Where("name", "count_book_draft")
				}).
				WithCount("Roles").
				Order("id").
				Find(&users))

			s.Require().Len(users, 2)
			s.Equal("count_user_books", users[0].Name)
			s.Equal(int64(2), users[0].BooksCount)
			s.Equal(int64(1), users[0].DraftCount)
			s.Equal(int64(1), users[0].RolesCount)
			s.Equal("count_user_without_books", users[1].Name)
			s.Equal(int64(0), users[1].BooksCount)
			s.Equal(int64(0), users[1].DraftCount)
			s.Equal(int64(0), users[1].RolesCount)

			// Omit still leaves the column out. As with GORM's Omit, the other
			// columns of the model are selected, so every count is requested.
			var omitted []userWithCounts
			s.Nil(query.Query().Model(&userWithCounts{}).Omit("Name").Where("name", "count_user_books").
				WithCount("Books").WithCount("Books as draft_count").WithCount("Roles").Find(&omitted))
			s.Require().Len(omitted, 1)
			s.Empty(omitted[0].Name)
			s.Equal(int64(2), omitted[0].BooksCount)
			s.Equal(int64(2), omitted[0].DraftCount)
			s.Equal(int64(1), omitted[0].RolesCount)

			// Cursor reads the count into the row.
			rows := 0
			for row := range query.Query().Model(&userWithCounts{}).Where("name", "count_user_books").WithCount("Books").Cursor() {
				s.Nil(row.Err())

				var user userWithCounts
				s.Nil(row.Scan(&user))
				s.Equal(int64(2), user.BooksCount)
				rows++
			}
			s.Equal(1, rows)

			// Pluck reads only its column.
			var names []string
			s.Nil(query.Query().Model(&userWithCounts{}).Where("name LIKE ?", "count_user_%").WithCount("Books").Order("id").Pluck("name", &names))
			s.Equal([]string{"count_user_books", "count_user_without_books"}, names)

			// The counts are not part of the row count.
			count, err := query.Query().Model(&userWithCounts{}).Where("name LIKE ?", "count_user_%").WithCount("Books").Count()
			s.Nil(err)
			s.Equal(int64(2), count)
		})
	}
}
