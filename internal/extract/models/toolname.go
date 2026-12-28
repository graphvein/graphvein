package models

// toolNames are the schema tools as their makers write them.
var toolNames = map[string]string{"sqlmodel": "SQLModel", "sqlalchemy": "SQLAlchemy", "prisma": "Prisma", "drizzle": "Drizzle", "typeorm": "TypeORM", "diesel": "Diesel", "alembic": "Alembic", "gorm": "GORM", "sequelize": "Sequelize",
	"django": "Django", "supabase_types": "Supabase types", "supabase": "Supabase", "prisma-migrate": "Prisma", "drizzle-kit": "Drizzle", "sequelize-migrations": "Sequelize", "typeorm-migrations": "TypeORM", "diesel-migrations": "Diesel", "gorm-v1": "GORM v1"}

// ToolName is a schema tool as its makers write it.
func ToolName(tool string) string {
	if n := toolNames[tool]; n != "" {
		return n
	}
	return tool
}
