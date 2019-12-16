#include <stdio.h>

char buffer[0x100];
int main(int argc, char** argv)
{
    FILE* fin = fopen(argv[1], "rb");
    FILE* fout = fopen(argv[2], "wb");

    int magic = 'AVRO';
    fwrite(&magic, 4, 1, fout);
    int length = fread(buffer, 1, sizeof(buffer), fin);
    fwrite(&length, 4, 1, fout);
    fwrite(buffer, length, 1, fout);
    fclose(fin);
    fclose(fout);
    return 0;
}