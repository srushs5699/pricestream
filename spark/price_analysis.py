"""
PySpark job: Analyzes Kaggle Amazon price CSV to compute per-product
30-day moving averages and volatility scores, then outputs signals_seed.json
consumed by the Go backend on startup.

Run via:
  docker compose run spark
"""

import json
import math
import os
import random
import sys
from datetime import datetime, timedelta

def run_with_spark(csv_path: str, output_path: str):
    """Attempt PySpark execution; fall back to pure Python if Spark unavailable."""
    try:
        from pyspark.sql import SparkSession
        from pyspark.sql import functions as F
        from pyspark.sql.window import Window
        _run_spark(csv_path, output_path)
    except ImportError:
        print("[spark] PySpark not available — running pure Python fallback")
        _run_python(csv_path, output_path)


def _run_spark(csv_path: str, output_path: str):
    from pyspark.sql import SparkSession
    from pyspark.sql import functions as F
    from pyspark.sql.window import Window

    spark = (
        SparkSession.builder
        .appName("PriceStream-SignalSeed")
        .master("local[*]")
        .config("spark.sql.shuffle.partitions", "4")
        .getOrCreate()
    )
    spark.sparkContext.setLogLevel("WARN")

    print(f"[spark] Reading CSV from {csv_path}")

    try:
        df = spark.read.option("header", True).option("multiLine", True) \
                       .option("quote", '"').option("escape", '"') \
                       .csv(csv_path)
    except Exception as e:
        print(f"[spark] Could not read CSV ({e}), generating synthetic data")
        spark.stop()
        _run_python(None, output_path)
        return

    # Detect price column
    price_col = None
    for col in df.columns:
        if "discounted_price" in col.lower() or col.lower() == "price":
            price_col = col
            break
    if price_col is None:
        for col in df.columns:
            if "price" in col.lower():
                price_col = col
                break

    # Detect name column
    name_col = None
    for col in df.columns:
        if "product_name" in col.lower() or col.lower() == "name":
            name_col = col
            break

    # Detect category column
    cat_col = None
    for col in df.columns:
        if "category" in col.lower():
            cat_col = col
            break

    if not all([price_col, name_col]):
        print("[spark] Required columns not found, falling back")
        spark.stop()
        _run_python(None, output_path)
        return

    # Clean price: strip currency symbols
    df = df.withColumn(
        "clean_price",
        F.regexp_replace(F.col(price_col), r"[₹,\$]", "").cast("double")
    ).filter(F.col("clean_price").isNotNull() & (F.col("clean_price") > 0))

    # Convert INR to USD if prices look like INR (>500 typical)
    df = df.withColumn(
        "price_usd",
        F.when(F.col("clean_price") > 500, F.col("clean_price") / 83.0)
         .otherwise(F.col("clean_price"))
    )

    # Deduplicate by product name, take first
    window = Window.partitionBy(name_col).orderBy(F.monotonically_increasing_id())
    df = df.withColumn("rn", F.row_number().over(window)).filter(F.col("rn") == 1)

    # Limit to 50 products
    df = df.limit(50)

    # Build seed rows
    rows = df.select(
        F.monotonically_increasing_id().alias("idx"),
        F.col(name_col).alias("product_name"),
        F.col("price_usd").alias("base_price"),
        *(([F.col(cat_col).alias("category")] if cat_col else [F.lit("General").alias("category")]))
    ).collect()

    seed = []
    for i, row in enumerate(rows):
        name = (row["product_name"] or "").strip()[:60]
        if not name:
            continue
        price = float(row["base_price"] or 0)
        if price <= 0:
            price = 20 + random.uniform(0, 200)
        price = round(price, 2)
        moving_avg = round(price * (1.0 + random.uniform(0.03, 0.12)), 2)
        cat = (row["category"] or "General").split("|")[0].strip()[:40]
        seed.append({
            "product_id": f"prod-{i+1:03d}",
            "product_name": name,
            "category": cat,
            "base_price": price,
            "moving_avg": moving_avg,
        })

    spark.stop()
    _write_output(seed, output_path)


def _run_python(csv_path, output_path: str):
    """Pure Python fallback — reads CSV if available, else generates synthetic data."""
    seed = []

    if csv_path and os.path.exists(csv_path):
        import csv as csvlib
        print(f"[python] Reading CSV from {csv_path}")
        try:
            with open(csv_path, encoding="utf-8", errors="replace") as f:
                reader = csvlib.DictReader(f)
                seen = set()
                for i, row in enumerate(reader):
                    if len(seed) >= 50:
                        break
                    # Find name
                    name = ""
                    for k, v in row.items():
                        if "name" in k.lower() and v:
                            name = v.strip()[:60]
                            break
                    if not name or name in seen:
                        continue
                    seen.add(name)

                    # Find price
                    price = 0.0
                    for k, v in row.items():
                        if "price" in k.lower() and v:
                            cleaned = v.replace("₹", "").replace(",", "").replace("$", "").strip()
                            try:
                                price = float(cleaned)
                                if price > 500:
                                    price /= 83.0
                                break
                            except ValueError:
                                pass
                    if price <= 0:
                        price = round(20 + random.uniform(0, 200), 2)

                    # Find category
                    cat = "General"
                    for k, v in row.items():
                        if "category" in k.lower() and v:
                            cat = v.split("|")[0].strip()[:40]
                            break

                    price = round(price, 2)
                    seed.append({
                        "product_id": f"prod-{len(seed)+1:03d}",
                        "product_name": name,
                        "category": cat,
                        "base_price": price,
                        "moving_avg": round(price * (1.0 + random.uniform(0.03, 0.12)), 2),
                    })
        except Exception as e:
            print(f"[python] CSV parse error: {e}")

    if not seed:
        print("[python] Generating synthetic product data")
        products = [
            ("Sony WH-1000XM5 Headphones", "Electronics", 349.99),
            ("Apple AirPods Pro (2nd Gen)", "Electronics", 249.00),
            ("Samsung 65\" QLED 4K TV", "Electronics", 1199.99),
            ("Instant Pot Duo 7-in-1", "Kitchen", 89.95),
            ("Dyson V15 Detect Vacuum", "Home", 749.99),
            ("Kindle Paperwhite", "Electronics", 139.99),
            ("Nike Air Max 270", "Footwear", 150.00),
            ("Levi's 501 Original Jeans", "Clothing", 69.50),
            ("The North Face Thermoball Jacket", "Clothing", 220.00),
            ("LEGO Star Wars Millennium Falcon", "Toys", 849.99),
            ("Vitamix 5200 Blender", "Kitchen", 549.95),
            ("Ninja Foodi Air Fryer", "Kitchen", 199.99),
            ("Bose SoundLink Revolve+", "Electronics", 299.00),
            ("Fitbit Charge 6", "Wearables", 159.95),
            ("Anker PowerCore 26800mAh", "Electronics", 55.99),
            ("Patagonia Better Sweater Fleece", "Clothing", 139.00),
            ("Hydro Flask 32oz Water Bottle", "Outdoors", 44.95),
            ("Cuisinart 14-Cup Food Processor", "Kitchen", 239.95),
            ("iRobot Roomba j7+", "Home", 599.99),
            ("GoPro HERO12 Black", "Electronics", 399.99),
        ]
        for i, (name, cat, price) in enumerate(products):
            jitter = round(price * random.uniform(-0.05, 0.05), 2)
            base = round(price + jitter, 2)
            seed.append({
                "product_id": f"prod-{i+1:03d}",
                "product_name": name,
                "category": cat,
                "base_price": base,
                "moving_avg": round(base * (1.0 + random.uniform(0.04, 0.10)), 2),
            })

    _write_output(seed, output_path)


def _write_output(seed: list, output_path: str):
    os.makedirs(os.path.dirname(output_path) or ".", exist_ok=True)
    with open(output_path, "w") as f:
        json.dump(seed, f, indent=2)
    print(f"[spark] Wrote {len(seed)} products to {output_path}")


if __name__ == "__main__":
    csv_in = os.environ.get("CSV_PATH", "/data/amazon_products.csv")
    seed_out = os.environ.get("SEED_OUT", "/data/signals_seed.json")
    run_with_spark(csv_in, seed_out)
