#include <libpq-fe.h>

#include <cstdlib>
#include <fstream>
#include <iostream>
#include <memory>
#include <stdexcept>
#include <string>
#include <vector>

struct MenuItem {
    std::string title;
    std::string query;
    std::vector<std::string> prompts;
};

const std::vector<MenuItem> menu = {
    {"List sources", "list_sources", {}},
    {"Find sources by category", "sources_by_category", {"Category name"}},
    {"List materials from a source", "materials_by_source", {"Source ID"}},
    {"List materials with notes", "materials_with_notes", {}},
    {"Count materials per source", "count_materials", {}},
    {"Find materials published since a date", "materials_since", {"Date (YYYY-MM-DD)"}},
    {"Add a material", "add_material", {"Source ID", "Title", "Link", "Date (YYYY-MM-DD)"}},
    {"Rename a material", "rename_material", {"Material ID", "New title"}},
    {"Delete a material", "delete_material", {"Material ID"}},
    {"Show one material", "show_material", {"Material ID"}}
};

// Each section starts with a line such as "-- @list_sources".
std::string readSql(const std::string& name) {
    std::ifstream file("portal.sql");
    if (!file) {
        throw std::runtime_error("Run the program from the folder containing portal.sql.");
    }

    std::string sql;
    std::string line;
    bool found = false;
    while (std::getline(file, line)) {
        if (!line.empty() && line.back() == '\r') {
            line.pop_back();
        }
        if (line.rfind("-- @", 0) == 0) {
            if (found) {
                break;
            }
            found = (line == "-- @" + name);
        } else if (found) {
            sql += line + '\n';
        }
    }
    if (sql.empty() || file.bad()) {
        throw std::runtime_error("Cannot read SQL section: " + name);
    }
    return sql;
}

using Result = std::unique_ptr<PGresult, decltype(&PQclear)>;

Result execute(PGconn* db, const std::string& sql,
               const std::vector<std::string>& args = {}) {
    std::vector<const char*> values;
    for (const std::string& arg : args) {
        values.push_back(arg.c_str());
    }

    // The setup section has several statements and takes no parameters.
    PGresult* raw = values.empty()
        ? PQexec(db, sql.c_str())
        : PQexecParams(db, sql.c_str(), static_cast<int>(values.size()),
                       nullptr, values.data(), nullptr, nullptr, 0);
    Result result(raw, PQclear);
    if (!result) {
        throw std::runtime_error(PQerrorMessage(db));
    }
    ExecStatusType status = PQresultStatus(result.get());
    if (status != PGRES_TUPLES_OK && status != PGRES_COMMAND_OK) {
        throw std::runtime_error(PQresultErrorMessage(result.get()));
    }
    return result;
}

void printResult(PGresult* result) {
    if (PQresultStatus(result) == PGRES_COMMAND_OK) {
        std::cout << "Rows changed: " << PQcmdTuples(result) << '\n';
        return;
    }
    if (PQntuples(result) == 0) {
        std::cout << "No rows found.\n";
        return;
    }

    for (int col = 0; col < PQnfields(result); ++col) {
        std::cout << (col == 0 ? "" : " | ") << PQfname(result, col);
    }
    std::cout << '\n';
    for (int row = 0; row < PQntuples(result); ++row) {
        for (int col = 0; col < PQnfields(result); ++col) {
            std::cout << (col == 0 ? "" : " | ");
            std::cout << (PQgetisnull(result, row, col) ? "NULL" : PQgetvalue(result, row, col));
        }
        std::cout << '\n';
    }
}

void demonstrateRollback(PGconn* db, const std::vector<std::string>& args) {
    const std::string update = readSql("rename_material");
    const std::string show = readSql("show_material");
    const std::string rollback = readSql("rollback");

    execute(db, readSql("begin"));
    bool changed = false;
    try {
        Result result = execute(db, update, args);
        changed = std::string(PQcmdTuples(result.get())) != "0";
        if (changed) {
            std::cout << "Inside the transaction:\n";
            printResult(execute(db, show, {args[0]}).get());
        } else {
            std::cout << "Rows changed: 0\n";
        }
    } catch (const std::exception& error) {
        std::cerr << "Error: " << error.what() << '\n';
    }
    execute(db, rollback);

    if (changed) {
        std::cout << "After ROLLBACK:\n";
        printResult(execute(db, show, {args[0]}).get());
    }
}

bool readArguments(const MenuItem& item, std::vector<std::string>& args) {
    for (const std::string& prompt : item.prompts) {
        std::cout << prompt << ": ";
        std::string value;
        if (!std::getline(std::cin, value)) {
            return false;
        }
        if (value.find_first_not_of(" \t\r") == std::string::npos ||
            value.find('\0') != std::string::npos) {
            std::cout << "Enter a non-empty text value.\n";
            return false;
        }
        args.push_back(value);
    }
    return true;
}

int main(int argc, char* argv[]) {
    bool setup = argc == 2 && std::string(argv[1]) == "--init";
    if (argc != 1 && !setup) {
        std::cerr << "Usage: osint_cpp [--init]\n";
        return 1;
    }

    const char* connection = std::getenv("OSINT_DB");
    if (!connection || !*connection) {
        connection = "host=127.0.0.1 port=5432 dbname=osint_portal user=postgres sslmode=disable connect_timeout=5";
    }
    std::unique_ptr<PGconn, decltype(&PQfinish)> db(PQconnectdb(connection), PQfinish);
    if (PQstatus(db.get()) != CONNECTION_OK) {
        std::cerr << "Connection error: " << PQerrorMessage(db.get());
        return 1;
    }

    if (setup) {
        try {
            execute(db.get(), readSql("setup"));
            std::cout << "Tables and demo data are ready.\n";
        } catch (const std::exception& error) {
            std::cerr << "Setup error: " << error.what() << '\n';
            return 1;
        }
        return 0;
    }

    const MenuItem rollbackItem = {"Demo: rename and roll back", "", {"Material ID", "Temporary title"}};
    while (true) {
        std::cout << "\nOSINT portal\n";
        for (std::size_t i = 0; i < menu.size(); ++i) {
            std::cout << i + 1 << ". " << menu[i].title << '\n';
        }
        std::cout << "11. " << rollbackItem.title << "\n0. Exit\nChoice: ";

        std::string choice;
        if (!std::getline(std::cin, choice) || choice == "0") {
            break;
        }
        const MenuItem* item = nullptr;
        for (std::size_t i = 0; i < menu.size(); ++i) {
            if (choice == std::to_string(i + 1)) {
                item = &menu[i];
                break;
            }
        }
        if (choice == "11") {
            item = &rollbackItem;
        }
        if (!item) {
            std::cout << "Unknown menu option.\n";
            continue;
        }

        std::vector<std::string> args;
        if (!readArguments(*item, args)) {
            if (!std::cin) {
                break;
            }
            continue;
        }
        try {
            if (choice == "11") {
                demonstrateRollback(db.get(), args);
            } else {
                printResult(execute(db.get(), readSql(item->query), args).get());
            }
        } catch (const std::exception& error) {
            std::cerr << "Error: " << error.what() << '\n';
            if (PQtransactionStatus(db.get()) != PQTRANS_IDLE) {
                return 1;
            }
        }
    }
}
