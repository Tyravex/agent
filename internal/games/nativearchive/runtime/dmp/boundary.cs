using System;
using System.IO;
using System.Linq;
using MessageStream2;
using DarkMultiPlayerCommon;

static class Program {
    static int checks;
    static void Check(bool valid) { if (!valid) throw new Exception("DMP boundary assertion failed"); checks++; }
    static void Rejected(Action operation) {
        try { operation(); } catch (IOException) { checks++; return; }
        throw new Exception("DMP invalid length accepted");
    }
    static byte[] Count(int count) { var bytes=BitConverter.GetBytes(count); if (BitConverter.IsLittleEndian) Array.Reverse(bytes); return bytes; }
    static void Invalid<T>() {
        foreach (int count in new[]{-1,int.MaxValue,65537}) Rejected(()=>{ using var reader=new MessageReader(Count(count)); reader.Read<T>(); });
        Rejected(()=>{using var reader=new MessageReader(Count(1));reader.Read<T>();});
    }
    static void Main() {
        Check(Common.MAX_MESSAGE_SIZE==8*1024*1024);
        Invalid<bool[]>(); Invalid<char[]>(); Invalid<decimal[]>(); Invalid<double[]>(); Invalid<float[]>();
        Invalid<int[]>(); Invalid<uint[]>(); Invalid<long[]>(); Invalid<ulong[]>(); Invalid<short[]>(); Invalid<ushort[]>(); Invalid<string[]>();
        Rejected(()=>{using var reader=new MessageReader(Count(int.MaxValue));reader.Read<byte[]>();});
        Rejected(()=>{using var reader=new MessageReader(Count(-1));reader.Read<byte[]>();});
        Rejected(()=>{using var reader=new MessageReader(Count(8*1024*1024+1));reader.Read<byte[]>();});
        var plain=System.Text.Encoding.UTF8.GetBytes("Tyravex original dedicated server fixture 73531");
        Check(Compression.Decompress(Compression.Compress(plain)).SequenceEqual(plain));
        using(var writer=new MessageWriter()) { writer.Write<string>("Tyravex fixture"); using var reader=new MessageReader(writer.GetMessageBytes()); Check(reader.Read<string>()=="Tyravex fixture"); }
        using(var writer=new MessageWriter()) { writer.Write<int[]>(new[]{1,2,73531}); using var reader=new MessageReader(writer.GetMessageBytes()); Check(reader.Read<int[]>().SequenceEqual(new[]{1,2,73531})); }
        Console.WriteLine("DMP_BOUNDARY_PROBE_PASS checks="+checks);
    }
}
