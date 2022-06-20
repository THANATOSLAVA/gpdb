import sys

if __name__ == "__main__":
    for i in range(3):
        print(str(i)+",'\x14'aa'"+",bb")
    sys.stderr.write("sth not important")
